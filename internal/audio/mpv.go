package audio

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// mpvPosRe matches the precise status line produced by --term-status-msg, e.g.
// "12.345678 / 225.000000". mpv updates it with a trailing \r (carriage
// return), so each line is split on \r rather than \n.
var mpvPosRe = regexp.MustCompile(`([0-9]+\.[0-9]+)\s*/\s*([0-9]+\.[0-9]+)`)

// mpvTimeRe matches mpv's default status line, e.g. "A: 00:01:23 / 00:03:45
// (37%)", kept as a fallback if the precise format is unavailable.
var mpvTimeRe = regexp.MustCompile(`A:\s*(\d+):(\d+):(\d+)\s*/\s*(\d+):(\d+):(\d+)`)

// mpvPlayer drives a fresh `mpv --no-video` process per track and reads the
// playback clock from mpv's stderr status lines. IPC controls pause without
// freezing the audio backend on Linux and Windows.
type mpvPlayer struct {
	bin   string
	pipe  string
	extra []string

	mu          sync.Mutex
	cmd         *exec.Cmd
	gen         int // bumped on every Play/Stop so stale readers exit quietly
	started     time.Time
	pausedAt    time.Time
	pausedTotal time.Duration
	lastPos     float64
	lastPosAt   time.Time
	duration    float64
	finished    bool
	closed      bool
}

func newMpvPlayer(bin string, extra []string) *mpvPlayer {
	return &mpvPlayer{bin: bin, extra: extra}
}

// Name identifies the player.
func (p *mpvPlayer) Name() string { return "mpv" }

// Play starts src (path or URL) with mpv, replacing the current track.
func (p *mpvPlayer) Play(src string, hintDuration float64) error {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return fmt.Errorf("mpv: player closed")
	}

	p.stopLocked()

	// mpv writes its status line to stderr as long as it is not --no-terminal,
	// and exits on its own when the track ends. The precise status format keeps
	// the progress bar smooth; the cache smooths network/streaming playback.
	args := []string{
		"--no-video",
		"--term-status-msg=${=time-pos} / ${=duration}",
		"--cache=yes",
		"--cache-secs=60",
		"--audio-buffer=0.5",
		"--cache-pause=yes",
		"--cache-pause-wait=2",
	}
	if usingWSLg() {
		// Match the WSLg RDP sink and give its PulseAudio bridge more scheduling slack.
		args = append(args, "--ao=pulse,", "--pulse-buffer=250", "--audio-samplerate=44100", "--audio-format=s16", "--audio-channels=stereo")
	}
	args = append(args, p.extra...)
	args, pipe, cleanup := mpvControlArgs(args)
	args = append(args, src)
	cmd := exec.Command(p.bin, args...)
	cmd.Stdout = io.Discard
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cleanup()
		return fmt.Errorf("mpv stderr: %w", err)
	}
	if err := cmd.Start(); err != nil {
		cleanup()
		return fmt.Errorf("start mpv: %w", err)
	}

	p.mu.Lock()
	p.gen++
	gen := p.gen
	p.cmd = cmd
	p.pipe = pipe
	p.started = time.Now()
	p.pausedAt = time.Time{}
	p.pausedTotal = 0
	p.lastPos = 0
	p.lastPosAt = time.Time{}
	p.duration = hintDuration
	p.finished = false
	p.mu.Unlock()

	go p.readStats(stderr, gen)
	go func() { defer cleanup(); p.wait(cmd, gen) }()
	return nil
}

// Pause suspends the player process.
func (p *mpvPlayer) Pause() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd == nil || p.cmd.Process == nil || !p.pausedAt.IsZero() {
		return nil
	}
	if err := p.setPause(true); err != nil {
		return err
	}
	p.lastPos = p.positionLocked()
	p.pausedAt = time.Now()
	return nil
}

// Resume continues a suspended player process.
func (p *mpvPlayer) Resume() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd == nil || p.cmd.Process == nil || p.pausedAt.IsZero() {
		return nil
	}
	if err := p.setPause(false); err != nil {
		return err
	}
	p.pausedTotal += time.Since(p.pausedAt)
	p.lastPosAt = time.Now()
	p.pausedAt = time.Time{}
	return nil
}

// Stop terminates playback.
func (p *mpvPlayer) Stop() error {
	p.stopLocked()
	return nil
}

// Close stops playback and marks the player unusable.
func (p *mpvPlayer) Close() error {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	p.stopLocked()
	return nil
}

func (p *mpvPlayer) stopLocked() {
	p.mu.Lock()
	cmd := p.cmd
	p.cmd = nil
	p.gen++ // invalidate the readers of the old process
	p.finished = false
	p.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = resumeProcess(cmd.Process) // a stopped process must wake to die
	_ = cmd.Process.Kill()
}

// Status reports the player's real state.
func (p *mpvPlayer) Status() (Status, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	playing := p.cmd != nil && p.cmd.Process != nil && p.pausedAt.IsZero()
	pos := p.positionLocked()
	return Status{
		Playing:  playing,
		Position: pos,
		Duration: p.duration,
		Finished: p.finished,
	}, nil
}

// positionLocked takes the last parsed clock when it is fresh, otherwise
// extrapolates from the wall clock.
func (p *mpvPlayer) positionLocked() float64 {
	if p.cmd == nil {
		return p.lastPos
	}
	if !p.pausedAt.IsZero() {
		return p.lastPos
	}
	if !p.lastPosAt.IsZero() && time.Since(p.lastPosAt) < 1500*time.Millisecond {
		return p.lastPos + time.Since(p.lastPosAt).Seconds()
	}
	elapsed := time.Since(p.started) - p.pausedTotal
	if elapsed < 0 {
		elapsed = 0
	}
	pos := elapsed.Seconds()
	if p.duration > 0 && pos > p.duration {
		pos = p.duration
	}
	if pos < p.lastPos {
		pos = p.lastPos
	}
	return pos
}

// readStats parses mpv's status lines for the playback clock. mpv terminates
// each status line with \r, hence the custom split.
func (p *mpvPlayer) readStats(r io.Reader, gen int) {
	br := bufio.NewReaderSize(r, 4096)
	for {
		line, err := br.ReadString('\r')
		if len(line) > 0 {
			var pos, dur float64
			var ok bool
			if m := mpvPosRe.FindStringSubmatch(line); m != nil {
				pos, _ = strconv.ParseFloat(m[1], 64)
				dur, _ = strconv.ParseFloat(m[2], 64)
				ok = true
			} else if m := mpvTimeRe.FindStringSubmatch(line); m != nil {
				pos = clockToSeconds(m[1], m[2], m[3])
				dur = clockToSeconds(m[4], m[5], m[6])
				ok = true
			}
			if ok {
				p.mu.Lock()
				if p.gen == gen && p.pausedAt.IsZero() {
					p.lastPos = pos
					p.lastPosAt = time.Now()
					if dur > 0 {
						p.duration = dur
					}
				}
				p.mu.Unlock()
			}
		}
		if err != nil {
			return
		}
	}
}

// wait reaps the process and flags a natural end of track.
func (p *mpvPlayer) wait(cmd *exec.Cmd, gen int) {
	err := cmd.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.gen != gen {
		return // superseded by a newer track
	}
	p.cmd = nil
	if err == nil && !p.closed {
		p.finished = true
		if p.duration > 0 {
			p.lastPos = p.duration
		}
	}
}

func clockToSeconds(h, m, s string) float64 {
	hh, _ := strconv.Atoi(h)
	mm, _ := strconv.Atoi(m)
	ss, _ := strconv.Atoi(s)
	return float64(hh*3600 + mm*60 + ss)
}

func usingWSLg() bool {
	return runtime.GOOS == "linux" && (os.Getenv("PULSE_SERVER") == "unix:/mnt/wslg/PulseServer" || os.Getenv("PULSE_SERVER") == "/mnt/wslg/PulseServer")
}

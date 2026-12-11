package audio

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// statRe matches ffplay's status line, e.g. "  12.34 M-A: -0.000 fd= 0 aq=...".
// The leading number is the player's own clock in seconds, which advances in
// step with the audio device (unlike a wall clock guess).
var statRe = regexp.MustCompile(`^\s*(-?[0-9]+\.[0-9]+)\s+[AM]-[AV]:`)

// ffplayPlayer drives `ffplay -nodisp` as the audio sink.
//
// Pause/resume is done with SIGSTOP/SIGCONT: ffplay's clock is the audio clock,
// so a stopped process continues exactly where it left off. Position comes from
// ffplay's status lines, with a wall-clock estimate as fallback.
type ffplayPlayer struct {
	bin   string
	probe string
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

func newFFplayPlayer(bin, probe string, extra []string) *ffplayPlayer {
	return &ffplayPlayer{bin: bin, probe: probe, extra: extra}
}

// Name identifies the player.
func (p *ffplayPlayer) Name() string { return "ffplay" }

// Play starts src (path or URL) with ffplay, replacing the current track.
func (p *ffplayPlayer) Play(src string, hintDuration float64) error {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return fmt.Errorf("ffplay: player closed")
	}

	p.stopLocked()

	dur := hintDuration
	if dur <= 0 && p.probe != "" && isLocalPath(src) {
		if d, err := probeDuration(p.probe, src); err == nil && d > 0 {
			dur = d
		}
	}

	args := []string{
		"-nodisp",   // audio only, no video window
		"-autoexit", // exit when the track ends
		"-hide_banner",
		"-loglevel", "error",
		"-stats", // keep the clock lines we parse for the position
	}
	if usingWSLg() {
		args = append(args, "-af", "aresample=44100:osf=s16:ochl=stereo")
	}
	args = append(args, p.extra...)
	cmd := exec.Command(p.bin, append(args, src)...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("ffplay stderr: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start ffplay: %w", err)
	}

	p.mu.Lock()
	p.gen++
	gen := p.gen
	p.cmd = cmd
	p.started = time.Now()
	p.pausedAt = time.Time{}
	p.pausedTotal = 0
	p.lastPos = 0
	p.lastPosAt = time.Time{}
	p.duration = dur
	p.finished = false
	p.mu.Unlock()

	go p.readStats(stderr, gen)
	go p.wait(cmd, gen)
	return nil
}

// Pause suspends the player process.
func (p *ffplayPlayer) Pause() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd == nil || p.cmd.Process == nil || !p.pausedAt.IsZero() {
		return nil
	}
	if err := suspendProcess(p.cmd.Process); err != nil {
		return err
	}
	p.lastPos = p.positionLocked()
	p.pausedAt = time.Now()
	return nil
}

// Resume continues a suspended player process.
func (p *ffplayPlayer) Resume() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd == nil || p.cmd.Process == nil || p.pausedAt.IsZero() {
		return nil
	}
	if err := resumeProcess(p.cmd.Process); err != nil {
		return err
	}
	p.pausedTotal += time.Since(p.pausedAt)
	p.lastPosAt = time.Now()
	p.pausedAt = time.Time{}
	return nil
}

// Stop terminates playback.
func (p *ffplayPlayer) Stop() error {
	p.stopLocked()
	return nil
}

// Close stops playback and marks the player unusable.
func (p *ffplayPlayer) Close() error {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	p.stopLocked()
	return nil
}

func (p *ffplayPlayer) stopLocked() {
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
	// The wait goroutine reaps the process; reaping here would race with it.
}

// Status reports the player's real state.
func (p *ffplayPlayer) Status() (Status, error) {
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
func (p *ffplayPlayer) positionLocked() float64 {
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

// readStats parses ffplay's status lines for the playback clock. Terminated
// status lines are separated by \r rather than \n, hence the custom split.
func (p *ffplayPlayer) readStats(r io.Reader, gen int) {
	br := bufio.NewReaderSize(r, 4096)
	for {
		line, err := br.ReadString('\r')
		if len(line) > 0 {
			if m := statRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
				if pos, perr := strconv.ParseFloat(m[1], 64); perr == nil {
					if pos < 0 {
						pos = 0 // ffplay reports a hair below zero while priming
					}
					p.mu.Lock()
					if p.gen == gen {
						p.lastPos = pos
						p.lastPosAt = time.Now()
					}
					p.mu.Unlock()
				}
			}
		}
		if err != nil {
			return
		}
	}
}

// wait reaps the process and flags a natural end of track.
func (p *ffplayPlayer) wait(cmd *exec.Cmd, gen int) {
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

// probeDuration reads a track's duration with ffprobe.
func probeDuration(probe, src string) (float64, error) {
	out, err := exec.Command(probe, "-v", "error",
		"-show_entries", "format=duration",
		"-of", "csv=p=0", src).Output()
	if err != nil {
		return 0, err
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0, err
	}
	return f, nil
}

// isLocalPath reports whether src is a filesystem path rather than a URL.
func isLocalPath(src string) bool {
	return !strings.HasPrefix(src, "http://") && !strings.HasPrefix(src, "https://")
}

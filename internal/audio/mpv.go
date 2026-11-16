package audio

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// mpvMsg is one line of mpv's JSON IPC protocol: either a command reply
// (request_id + error) or an event.
type mpvMsg struct {
	RequestID int             `json:"request_id"`
	Error     string          `json:"error"`
	Data      json.RawMessage `json:"data"`
	Event     string          `json:"event"`
	Reason    string          `json:"reason"`
}

// mpvPlayer drives a long-lived `mpv --idle` instance over its JSON IPC socket.
// mpv is the preferred sink: it reports time-pos/duration directly and handles
// gapless track switching far better than a fresh process per song.
type mpvPlayer struct {
	bin   string
	sock  string
	extra []string

	cmd  *exec.Cmd
	conn io.ReadWriteCloser

	writeMu sync.Mutex

	mu      sync.Mutex
	pending map[int]chan mpvMsg
	nextID  int

	finished bool
	duration float64
	closed   bool
}

func newMpvPlayer(bin string, extra []string) *mpvPlayer {
	return &mpvPlayer{bin: bin, extra: extra, pending: map[int]chan mpvMsg{}}
}

// newMpvWithConn builds a player on an existing IPC connection (tests).
func newMpvWithConn(conn io.ReadWriteCloser) *mpvPlayer {
	p := &mpvPlayer{pending: map[int]chan mpvMsg{}}
	p.attach(conn)
	return p
}

// Name identifies the player.
func (p *mpvPlayer) Name() string { return "mpv" }

// attach wires an IPC connection and starts the reader.
func (p *mpvPlayer) attach(conn io.ReadWriteCloser) {
	p.conn = conn
	go p.readLoop(conn)
}

// start launches mpv in idle mode and connects to its IPC socket.
func (p *mpvPlayer) start() error {
	if p.conn != nil {
		return nil
	}
	if p.sock == "" {
		p.sock = mpvSockPath()
	}
	_ = os.Remove(p.sock) // stale unix socket from a crashed run

	args := []string{
		"--no-video",
		"--idle=yes", // keep the instance alive between tracks
		"--really-quiet",
		"--no-terminal",
		"--input-ipc-server=" + p.sock,
	}
	args = append(args, p.extra...)
	cmd := exec.Command(p.bin, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start mpv: %w", err)
	}
	p.cmd = cmd

	deadline := time.Now().Add(8 * time.Second)
	for {
		conn, err := dialMPV(p.sock)
		if err == nil {
			p.attach(conn)
			return nil
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			return fmt.Errorf("mpv IPC socket %s did not appear: %w", p.sock, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Play loads src and starts it.
func (p *mpvPlayer) Play(src string, hintDuration float64) error {
	if err := p.start(); err != nil {
		return err
	}
	p.mu.Lock()
	p.finished = false
	p.duration = hintDuration
	p.mu.Unlock()

	if _, err := p.call("set_property", "pause", false); err != nil {
		return err
	}
	if _, err := p.call("loadfile", src, "replace"); err != nil {
		return err
	}
	return nil
}

// Pause pauses playback.
func (p *mpvPlayer) Pause() error {
	_, err := p.call("set_property", "pause", true)
	return err
}

// Resume resumes playback.
func (p *mpvPlayer) Resume() error {
	_, err := p.call("set_property", "pause", false)
	return err
}

// Stop unloads the current track.
func (p *mpvPlayer) Stop() error {
	p.mu.Lock()
	p.finished = false
	p.mu.Unlock()
	_, err := p.call("stop")
	return err
}

// Close quits mpv and removes the socket.
func (p *mpvPlayer) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.mu.Unlock()

	if p.conn != nil {
		_, _ = p.call("quit")
		_ = p.conn.Close()
	}
	if p.cmd != nil && p.cmd.Process != nil {
		done := make(chan struct{})
		go func() { _, _ = p.cmd.Process.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = p.cmd.Process.Kill()
		}
	}
	if p.sock != "" {
		_ = os.Remove(p.sock)
	}
	return nil
}

// Status queries mpv for the real playback state.
func (p *mpvPlayer) Status() (Status, error) {
	if p.conn == nil {
		return Status{Finished: p.isFinished()}, nil
	}
	st := Status{}
	paused, err := p.getBool("pause")
	if err != nil {
		return Status{Finished: p.isFinished()}, nil
	}
	idle, _ := p.getBool("idle-active")
	pos, _ := p.getFloat("time-pos")
	dur, _ := p.getFloat("duration")
	eof, _ := p.getBool("eof-reached")

	p.mu.Lock()
	hint := p.duration
	p.mu.Unlock()
	if dur <= 0 {
		dur = hint
	}

	st.Playing = !paused && !idle
	st.Position = pos
	st.Duration = dur
	st.Finished = eof || p.isFinished()
	return st, nil
}

func (p *mpvPlayer) isFinished() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.finished
}

// getFloat reads a numeric property (null -> 0).
func (p *mpvPlayer) getFloat(name string) (float64, error) {
	raw, err := p.call("get_property", name)
	if err != nil {
		return 0, err
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0, nil // null / unavailable
	}
	return f, nil
}

// getBool reads a boolean property.
func (p *mpvPlayer) getBool(name string) (bool, error) {
	raw, err := p.call("get_property", name)
	if err != nil {
		return false, err
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return false, nil
	}
	return b, nil
}

// call sends a command and waits for its reply.
func (p *mpvPlayer) call(args ...any) (json.RawMessage, error) {
	if p.conn == nil {
		return nil, fmt.Errorf("mpv: not running")
	}
	p.mu.Lock()
	p.nextID++
	id := p.nextID
	ch := make(chan mpvMsg, 1)
	p.pending[id] = ch
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		delete(p.pending, id)
		p.mu.Unlock()
	}()

	payload, err := json.Marshal(map[string]any{"command": args, "request_id": id})
	if err != nil {
		return nil, err
	}
	payload = append(payload, '\n')
	p.writeMu.Lock()
	_, err = p.conn.Write(payload)
	p.writeMu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("mpv: write: %w", err)
	}

	select {
	case msg := <-ch:
		if msg.Error != "" && msg.Error != "success" {
			return nil, fmt.Errorf("mpv: %s", msg.Error)
		}
		return msg.Data, nil
	case <-time.After(5 * time.Second):
		return nil, fmt.Errorf("mpv: command %v timed out", args)
	}
}

// readLoop dispatches replies and tracks end-of-file events.
func (p *mpvPlayer) readLoop(conn io.ReadWriteCloser) {
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var msg mpvMsg
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}
		if msg.Event != "" {
			if msg.Event == "end-file" && msg.Reason == "eof" {
				p.mu.Lock()
				p.finished = true
				p.mu.Unlock()
			}
			continue
		}
		p.mu.Lock()
		ch, ok := p.pending[msg.RequestID]
		p.mu.Unlock()
		if ok {
			select {
			case ch <- msg:
			default:
			}
		}
	}
}

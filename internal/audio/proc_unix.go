//go:build !windows

package audio

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// suspendProcess freezes a running player (SIGSTOP).
func suspendProcess(p *os.Process) error { return p.Signal(syscall.SIGSTOP) }

// resumeProcess continues a frozen player (SIGCONT).
func resumeProcess(p *os.Process) error { return p.Signal(syscall.SIGCONT) }

// A private directory keeps other local users out of mpv's control socket.
func mpvControlArgs(args []string) ([]string, string, func()) {
	if runtime.GOOS == "linux" {
		if dir, err := os.MkdirTemp("", "liltune-"); err == nil {
			path := filepath.Join(dir, "ipc")
			cleanup := func() { _ = os.Remove(path); _ = os.Remove(dir) }
			if len(path) < 108 {
				return append(args, "--input-ipc-server="+path), path, cleanup
			}
			cleanup()
		}
	}
	return args, "", func() {}
}

func (p *mpvPlayer) setPause(paused bool) error {
	if p.pipe == "" {
		if paused {
			return suspendProcess(p.cmd.Process)
		}
		return resumeProcess(p.cmd.Process)
	}
	// SIGSTOP starves the output buffer. Let mpv pause the device itself.
	deadline := time.Now().Add(350 * time.Millisecond)
	for {
		conn, err := net.DialTimeout("unix", p.pipe, 50*time.Millisecond)
		if err != nil {
			if time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			return fmt.Errorf("mpv IPC: %w", err)
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(250 * time.Millisecond))
		if _, err = fmt.Fprintf(conn, `{"command":["set_property","pause",%t]}`+"\n", paused); err != nil {
			return err
		}
		var reply struct {
			Error string `json:"error"`
		}
		decoder := json.NewDecoder(conn)
		for reply.Error == "" {
			if err := decoder.Decode(&reply); err != nil {
				return err
			}
		}
		if reply.Error != "success" {
			return fmt.Errorf("mpv pause: %s", reply.Error)
		}
		return nil
	}
}

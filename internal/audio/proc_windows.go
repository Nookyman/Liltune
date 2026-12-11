//go:build windows

package audio

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// Windows cannot suspend an arbitrary child process without undocumented APIs,
// so pausing a player process is reported as unsupported.
var errPauseUnsupported = errors.New(
	"Windows 下请使用 mpv 暂停和恢复播放")

// suspendProcess reports that the player cannot be frozen on Windows.
func suspendProcess(*os.Process) error { return errPauseUnsupported }

// resumeProcess reports that the player cannot be frozen on Windows.
func resumeProcess(*os.Process) error { return errPauseUnsupported }

// mpv's IPC server accepts newline-delimited commands over a named pipe.
func mpvControlArgs(args []string) ([]string, string, func()) {
	name := `\\.\pipe\liltune-` + rand.Text()
	return append(args, "--input-ipc-server="+name), name, func() {}
}

func (p *mpvPlayer) setPause(paused bool) error {
	pipe, err := os.OpenFile(p.pipe, os.O_RDWR, 0)
	// mpv may still be closing the previous connection after a quick toggle.
	for i := 0; i < 25 && (errors.Is(err, syscall.Errno(231)) || os.IsNotExist(err)); i++ {
		time.Sleep(10 * time.Millisecond)
		pipe, err = os.OpenFile(p.pipe, os.O_RDWR, 0)
	}
	if err != nil {
		return fmt.Errorf("mpv IPC: %w", err)
	}
	defer pipe.Close()
	_, err = fmt.Fprintf(pipe, `{"command":["set_property","pause",%t]}`+"\n", paused)
	return err
}

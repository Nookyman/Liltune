//go:build windows

package audio

import (
	"errors"
	"os"
)

// Windows cannot suspend an arbitrary child process without undocumented APIs,
// so pausing an ffplay sink is reported as unsupported. mpv (which has real
// pause support over its IPC socket) is the recommended player there.
var errPauseUnsupported = errors.New(
	"pausing ffplay is not supported on Windows; install mpv (winget install mpv) and set backend.player: mpv")

// suspendProcess reports that ffplay cannot be frozen on Windows.
func suspendProcess(*os.Process) error { return errPauseUnsupported }

// resumeProcess reports that ffplay cannot be frozen on Windows.
func resumeProcess(*os.Process) error { return errPauseUnsupported }

//go:build windows

package audio

import (
	"errors"
	"os"
)

// Windows cannot suspend an arbitrary child process without undocumented APIs,
// so pausing a player process is reported as unsupported.
var errPauseUnsupported = errors.New(
	"暂停/恢复在 Windows 上暂不支持（无法冻结播放进程）")

// suspendProcess reports that the player cannot be frozen on Windows.
func suspendProcess(*os.Process) error { return errPauseUnsupported }

// resumeProcess reports that the player cannot be frozen on Windows.
func resumeProcess(*os.Process) error { return errPauseUnsupported }

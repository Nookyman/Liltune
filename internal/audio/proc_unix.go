//go:build !windows

package audio

import (
	"os"
	"syscall"
)

// suspendProcess freezes a running player (SIGSTOP).
func suspendProcess(p *os.Process) error { return p.Signal(syscall.SIGSTOP) }

// resumeProcess continues a frozen player (SIGCONT).
func resumeProcess(p *os.Process) error { return p.Signal(syscall.SIGCONT) }

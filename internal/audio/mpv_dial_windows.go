//go:build windows

package audio

import (
	"fmt"
	"io"
	"os"
)

// mpvSockPath is the IPC endpoint mpv listens on: Windows has no unix domain
// sockets for the general case, so mpv creates a named pipe instead.
func mpvSockPath() string {
	return fmt.Sprintf(`\\.\pipe\netease-mpv-%d`, os.Getpid())
}

// dialMPV connects to mpv's named pipe. Opening a pipe that does not exist yet
// fails immediately, which the caller retries while mpv starts up.
func dialMPV(path string) (io.ReadWriteCloser, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return f, nil
}

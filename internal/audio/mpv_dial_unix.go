//go:build !windows

package audio

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
)

// mpvSockPath is the IPC socket mpv listens on (a unix domain socket).
func mpvSockPath() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("netease-mpv-%d.sock", os.Getpid()))
}

// dialMPV connects to mpv's IPC socket.
func dialMPV(path string) (io.ReadWriteCloser, error) {
	conn, err := net.Dial("unix", path)
	if err != nil {
		return nil, err
	}
	return conn, nil
}

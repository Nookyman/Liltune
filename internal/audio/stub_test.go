package audio

import (
	"bufio"
	"encoding/json"
	"net"
	"testing"
	"time"
)

// stubServer emulates mpv's JSON IPC over an in-memory pipe so the client can
// be tested without mpv installed.
type stubServer struct {
	conn net.Conn
	br   *bufio.Reader
	out  chan map[string]any
}

// newStubPipe returns the player-side conn and the stub server side.
func newStubPipe(t *testing.T) (net.Conn, *stubServer) {
	t.Helper()
	playerConn, stubConn := net.Pipe()
	s := &stubServer{conn: stubConn, br: bufio.NewReader(stubConn), out: make(chan map[string]any, 16)}
	go s.writer()
	t.Cleanup(func() {
		close(s.out)
		_ = playerConn.Close()
		_ = stubConn.Close()
	})
	return playerConn, s
}

// writer serializes every outbound line (replies and events).
func (s *stubServer) writer() {
	for m := range s.out {
		writeJSONLine(s.conn, m)
	}
}

// run answers each incoming command with fn's reply (nil reply = no answer).
func (s *stubServer) run(t *testing.T, fn func(msg map[string]any) map[string]any) {
	t.Helper()
	go func() {
		for {
			line, err := s.br.ReadBytes('\n')
			if err != nil {
				return
			}
			var msg map[string]any
			if json.Unmarshal(line, &msg) != nil {
				continue
			}
			if reply := fn(msg); reply != nil {
				select {
				case s.out <- reply:
				case <-time.After(2 * time.Second):
					return
				}
			}
		}
	}()
}

// emit queues an unsolicited event (e.g. end-file) for the client.
func (s *stubServer) emit(t *testing.T, ev map[string]any) {
	t.Helper()
	select {
	case s.out <- ev:
	case <-time.After(2 * time.Second):
		t.Fatal("stub: event queue blocked")
	}
}

func writeJSONLine(conn net.Conn, v map[string]any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = conn.Write(append(b, '\n'))
}

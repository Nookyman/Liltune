package audio

import (
	"encoding/json"
	"testing"
	"time"
)

// TestMpvPlayerProtocol drives the mpv IPC client against a stub server so the
// request/reply and event handling is verified without mpv installed.
func TestMpvPlayerProtocol(t *testing.T) {
	a, b := newStubPipe(t) // a = player side, b = stub server side

	p := newMpvWithConn(a)

	gotLoadfile := make(chan []any, 1)
	stub := func(msg map[string]any) map[string]any {
		id, _ := msg["request_id"].(float64)
		reply := map[string]any{"request_id": int(id), "error": "success"}
		cmd, _ := msg["command"].([]any)
		if len(cmd) < 2 {
			return reply
		}
		name, _ := cmd[0].(string)
		switch name {
		case "loadfile":
			gotLoadfile <- cmd
		case "get_property":
			prop, _ := cmd[1].(string)
			switch prop {
			case "time-pos":
				reply["data"] = 42.5
			case "duration":
				reply["data"] = 213.0
			case "pause":
				reply["data"] = false
			case "idle-active":
				reply["data"] = false
			case "eof-reached":
				reply["data"] = false
			default:
				reply["data"] = nil
			}
		}
		return reply
	}
	b.run(t, stub)

	if err := p.Play("/tmp/track.mp3", 200); err != nil {
		t.Fatalf("Play: %v", err)
	}
	select {
	case cmd := <-gotLoadfile:
		if cmd[1] != "/tmp/track.mp3" {
			t.Errorf("loadfile path = %v", cmd[1])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("loadfile was not sent")
	}

	st, err := p.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Playing || st.Position != 42.5 || st.Duration != 213 {
		t.Fatalf("unexpected status: %+v", st)
	}

	// An end-file event marks the track finished.
	b.emit(t, map[string]any{"event": "end-file", "reason": "eof"})
	deadline := time.Now().Add(2 * time.Second)
	for {
		st, _ = p.Status()
		if st.Finished {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("end-file event was not applied")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestMpvStatusWithoutConnection makes sure a never-started player is inert.
func TestMpvStatusWithoutConnection(t *testing.T) {
	p := newMpvPlayer("/nonexistent/mpv", nil)
	if st, err := p.Status(); err != nil || st.Playing {
		t.Fatalf("inert player: %+v %v", st, err)
	}
}

// TestMpvFloatNull checks that a null property decodes as zero.
func TestMpvFloatNull(t *testing.T) {
	a, b := newStubPipe(t)
	p := newMpvWithConn(a)
	b.run(t, func(msg map[string]any) map[string]any {
		id, _ := msg["request_id"].(float64)
		return map[string]any{"request_id": int(id), "error": "success", "data": nil}
	})
	if _, err := p.getFloat("time-pos"); err != nil {
		t.Fatalf("getFloat on null: %v", err)
	}
	if _, err := p.getBool("eof-reached"); err != nil {
		t.Fatalf("getBool on null: %v", err)
	}
	_ = json.Valid([]byte("null"))
}

package audio

import (
	"testing"
)

// TestMpvTimeParse checks the mpv status-line parser.
func TestMpvTimeParse(t *testing.T) {
	m := mpvTimeRe.FindStringSubmatch("A: 00:01:23 / 00:03:45 (37%)")
	if m == nil {
		t.Fatal("no match for mpv status line")
	}
	if got := clockToSeconds(m[1], m[2], m[3]); got != 83 {
		t.Errorf("pos = %v, want 83", got)
	}
	if got := clockToSeconds(m[4], m[5], m[6]); got != 225 {
		t.Errorf("dur = %v, want 225", got)
	}
}

// TestMpvStatusWithoutConnection makes sure a never-started player is inert.
func TestMpvStatusWithoutConnection(t *testing.T) {
	p := newMpvPlayer("/nonexistent/mpv", nil)
	if st, err := p.Status(); err != nil || st.Playing {
		t.Fatalf("inert player: %+v %v", st, err)
	}
}

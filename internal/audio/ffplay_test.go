package audio

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// writeTestWAV writes a mono 8 kHz PCM tone of the given length, so playback
// tests need no network and no external media files.
func writeTestWAV(t *testing.T, path string, seconds float64) {
	t.Helper()
	const rate = 8000
	n := int(float64(rate) * seconds)
	data := make([]byte, n*2)
	for i := 0; i < n; i++ {
		v := int16(3000 * math.Sin(2*math.Pi*440*float64(i)/rate))
		binary.LittleEndian.PutUint16(data[i*2:], uint16(v))
	}

	var b []byte
	b = append(b, "RIFF"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(36+len(data)))
	b = append(b, "WAVEfmt "...)
	b = binary.LittleEndian.AppendUint32(b, 16)   // fmt chunk size
	b = binary.LittleEndian.AppendUint16(b, 1)    // PCM
	b = binary.LittleEndian.AppendUint16(b, 1)    // mono
	b = binary.LittleEndian.AppendUint32(b, rate) // sample rate
	b = binary.LittleEndian.AppendUint32(b, rate*2)
	b = binary.LittleEndian.AppendUint16(b, 2) // block align
	b = binary.LittleEndian.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(data)))
	b = append(b, data...)

	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatalf("write wav: %v", err)
	}
}

// waitFor polls until cond is true or the deadline passes.
func waitFor(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// TestFFplayPlayback exercises the ffplay sink end to end: it must start, keep
// the audio clock in step with the wall clock (the regression that made API
// mode stutter), pause, resume and report a natural end of track.
func TestFFplayPlayback(t *testing.T) {
	bin := findBinary("ffplay")
	if bin == "" {
		t.Skip("ffplay not installed")
	}
	// The assertions below are about this package's clock accounting, not about
	// the sound card, so pace against SDL's dummy device: on VMs with an
	// emulated card the real device runs at a fraction of real time (see
	// TestAudioDevicePace) and would fail every player identically.
	t.Setenv("SDL_AUDIODRIVER", "dummy")
	path := filepath.Join(t.TempDir(), "tone.wav")
	writeTestWAV(t, path, 3)

	p := newFFplayPlayer(bin, findProbe(), nil)
	defer p.Close()

	if err := p.Play(path, 0); err != nil {
		t.Fatalf("Play: %v", err)
	}
	waitFor(t, 5*time.Second, "playback to start", func() bool {
		st, err := p.Status()
		return err == nil && st.Playing && st.Position > 0.2
	})

	st, err := p.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Duration < 2.5 || st.Duration > 3.5 {
		t.Errorf("duration: got %.2fs, want ~3s", st.Duration)
	}

	// The audio clock must track wall time 1:1 (headless Chrome ran at ~50%).
	before, _ := p.Status()
	time.Sleep(1 * time.Second)
	after, _ := p.Status()
	ratio := (after.Position - before.Position) / 1.0
	if ratio < 0.7 || ratio > 1.35 {
		t.Errorf("audio clock runs at %.2fx real time, want ~1.0x", ratio)
	}

	// Pause freezes the clock, resume restarts it.
	if runtime.GOOS != "windows" {
		if err := p.Pause(); err != nil {
			t.Fatalf("Pause: %v", err)
		}
		pausedAt, _ := p.Status()
		time.Sleep(400 * time.Millisecond)
		stillPaused, _ := p.Status()
		if stillPaused.Position-pausedAt.Position > 0.3 {
			t.Errorf("position advanced while paused: %.2f -> %.2f", pausedAt.Position, stillPaused.Position)
		}
		if err := p.Resume(); err != nil {
			t.Fatalf("Resume: %v", err)
		}
	}

	// The track ends on its own and reports Finished.
	waitFor(t, 8*time.Second, "track to finish", func() bool {
		st, err := p.Status()
		return err == nil && st.Finished
	})
	st, _ = p.Status()
	if st.Playing {
		t.Error("finished track still reports Playing")
	}
}

// TestAudioDevicePace reports how fast the machine's audio device actually
// consumes samples. A device that is far off 1.0x makes every player stutter,
// so the number is worth surfacing in test output.
func TestAudioDevicePace(t *testing.T) {
	bin := findBinary("ffplay")
	if bin == "" {
		t.Skip("ffplay not installed")
	}
	path := filepath.Join(t.TempDir(), "tone.wav")
	writeTestWAV(t, path, 3)

	p := newFFplayPlayer(bin, findProbe(), nil)
	defer p.Close()
	if err := p.Play(path, 0); err != nil {
		t.Fatalf("Play: %v", err)
	}
	defer p.Stop()
	waitFor(t, 6*time.Second, "playback to start", func() bool {
		st, err := p.Status()
		return err == nil && st.Position > 0.2
	})
	before, _ := p.Status()
	time.Sleep(time.Second)
	after, _ := p.Status()
	ratio := after.Position - before.Position
	t.Logf("audio device pace: %.2fx real time (1.00x is healthy; headless Chrome on this "+
		"machine measured 0.50x, which is why API mode used to stutter)", ratio)
	if ratio < 0.7 || ratio > 1.35 {
		t.Logf("WARNING: this machine's audio output is %.2fx — playback will sound slow/stuttery "+
			"in every player; check the sound card/driver", ratio)
	}
}

// TestResolve covers player selection, including the explicit "browser" mode.
func TestResolve(t *testing.T) {
	if _, err := Resolve(Options{Player: "browser"}); !errors.Is(err, ErrNoPlayer) {
		t.Errorf(`Resolve("browser") = %v, want ErrNoPlayer`, err)
	}
	if _, err := Resolve(Options{Player: "auto", Path: "/nonexistent/binary"}); err != nil {
		t.Fatalf("explicit path: %v", err)
	}
	p, err := Resolve(Options{Player: "ffplay"})
	if err != nil {
		if errors.Is(err, ErrNoPlayer) {
			t.Skip("ffplay not installed")
		}
		t.Fatalf("Resolve(ffplay): %v", err)
	}
	if p.Name() != "ffplay" {
		t.Errorf("name = %q", p.Name())
	}
}

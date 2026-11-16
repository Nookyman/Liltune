package ncm

import (
	"encoding/binary"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"netease/internal/audio"
	"netease/internal/model"
	"netease/internal/player"
)

// toneWAV builds a mono 8 kHz PCM tone so the fake API can serve real audio.
func toneWAV(seconds float64) []byte {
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
	b = binary.LittleEndian.AppendUint32(b, 16)
	b = binary.LittleEndian.AppendUint16(b, 1)
	b = binary.LittleEndian.AppendUint16(b, 1)
	b = binary.LittleEndian.AppendUint32(b, rate)
	b = binary.LittleEndian.AppendUint32(b, rate*2)
	b = binary.LittleEndian.AppendUint16(b, 2)
	b = binary.LittleEndian.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(data)))
	return append(b, data...)
}

// TestNativePlayback exercises API-mode playback end to end: song URL from the
// API server, download into the local cache, native player output, real-time
// position, and automatic advance to the next track when the song ends.
func TestNativePlayback(t *testing.T) {
	if len(audio.Available()) == 0 {
		t.Skip("no native player installed (mpv/ffplay)")
	}
	// Judge our own clock handling, not the sound card.
	t.Setenv("SDL_AUDIODRIVER", "dummy")

	wav := toneWAV(3)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "song/url/v1":
			id := r.URL.Query().Get("id")
			_, _ = w.Write([]byte(`{"code":200,"data":[{"id":` + id + `,"url":"` + srv.URL + `/audio/` + id + `.mp3"}]}`))
		case "song/detail":
			_, _ = w.Write([]byte(`{"code":200,"songs":[{"dt":3000}]}`))
		default:
			if strings.HasPrefix(r.URL.Path, "/audio/") {
				w.Header().Set("Content-Type", "audio/wav")
				_, _ = w.Write(wav)
				return
			}
			_, _ = w.Write([]byte(`{"code":200}`))
		}
	}))
	defer srv.Close()

	pl, err := audio.Resolve(audio.Options{})
	if err != nil {
		t.Fatalf("resolve player: %v", err)
	}
	cache, err := audio.NewCache(t.TempDir())
	if err != nil {
		t.Fatalf("cache: %v", err)
	}

	q := player.NewQueue()
	c := NewController(nil, srv.URL, "standard", "", false, q)
	c.ConfigureAudio(pl, cache, true)
	t.Cleanup(func() { _ = c.Close() })

	if c.NeedsBrowser() {
		t.Fatal("native player must not require a browser")
	}

	songs := []model.Song{
		{ID: "1", Name: "第一首", Artists: "测试"},
		{ID: "2", Name: "第二首", Artists: "测试"},
	}
	q.SetSongs(songs)
	q.SetCurrent(1)

	start := time.Now()
	if err := c.Play(songs[0]); err != nil {
		t.Fatalf("Play: %v", err)
	}
	t.Logf("play command took %v", time.Since(start))

	// The track must land in the cache as a complete file.
	path, ok := cache.Lookup("1")
	if !ok {
		t.Fatal("track was not cached")
	}
	if st, err := os.Stat(path); err != nil || st.Size() != int64(len(wav)) {
		t.Fatalf("cached file: %v size=%d want %d", err, st.Size(), len(wav))
	}
	if filepath.Base(path) != "1.mp3" {
		t.Errorf("cache file name = %q", filepath.Base(path))
	}

	// Wait for playback to actually start.
	deadline := time.Now().Add(6 * time.Second)
	for {
		st, err := c.Status()
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		if st.Playing && st.Position > 0.3 {
			if st.Song == nil || st.Song.ID != "1" {
				t.Fatalf("wrong current song: %+v", st.Song)
			}
			if st.Duration < 2.5 || st.Duration > 3.5 {
				t.Errorf("duration = %.2f, want ~3", st.Duration)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("playback did not start (status %+v)", st)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Position must advance in step with wall time (the API-mode stutter was a
	// clock running at half speed).
	before, _ := c.Status()
	time.Sleep(time.Second)
	after, _ := c.Status()
	ratio := after.Position - before.Position
	t.Logf("position advanced %.2fs in 1s wall time", ratio)
	if ratio < 0.7 || ratio > 1.35 {
		t.Errorf("playback clock runs at %.2fx real time, want ~1.0x", ratio)
	}

	// Pause/resume through the controller must reach the player.
	if err := c.Pause(); err != nil {
		t.Fatalf("Pause: %v", err)
	}
	paused, _ := c.Status()
	if paused.Playing {
		t.Error("still playing after Pause")
	}
	if err := c.Resume(); err != nil {
		t.Fatalf("Resume: %v", err)
	}

	// When the track ends the controller advances to the next queue entry.
	deadline = time.Now().Add(10 * time.Second)
	for {
		st, _ := c.Status()
		if st.Song != nil && st.Song.ID == "2" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("did not auto-advance to the next track (status %+v)", st)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

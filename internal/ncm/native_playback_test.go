package ncm

import (
	"encoding/binary"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"liltune/internal/audio"
	"liltune/internal/model"
	"liltune/internal/player"
)

// toneWAV builds a mono 8 kHz PCM tone so the fake music source can serve real
// audio.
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

// TestNativePlayback exercises direct-mode playback end to end: song URL from
// the client, download into the local cache, native player output, real-time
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
		if r.URL.Path == "/trial" {
			t.Error("trial clip reached audio transport")
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(wav)
	}))
	defer srv.Close()

	var resolutions atomic.Int32
	cli := &fakeClient{handler: func(path string, q url.Values) ([]byte, error) {
		switch path {
		case "/song/url/v1":
			resolutions.Add(1)
			id := q.Get("id")
			if id == "1" && q.Get("level") == "lossless" {
				return []byte(`{"data":[{"url":"` + srv.URL + `/trial","freeTrialInfo":{"start":0,"end":1}}]}`), nil
			}
			return []byte(`{"data":[{"id":` + id + `,"url":"` + srv.URL + `/audio/` + id + `.mp3"}]}`), nil
		case "/song/detail":
			return []byte(`{"songs":[{"dt":3000}]}`), nil
		}
		return []byte(`{"code":200}`), nil
	}}

	opts := audio.Options{}
	if audio.Available()[0] == "mpv" {
		opts.Args = []string{"--no-config", "--ao=null"}
	}
	pl, err := audio.Resolve(opts)
	if err != nil {
		t.Fatalf("resolve player: %v", err)
	}
	cache, err := audio.NewCache(t.TempDir())
	if err != nil {
		t.Fatalf("cache: %v", err)
	}

	q := player.NewQueue()
	c := NewController("lossless", "", false, q, cli)
	c.ConfigureAudio(pl, cache, true)
	_ = c.SetMode(model.ModeSequential)
	t.Cleanup(func() { _ = c.Close() })

	songs := []model.Song{
		{ID: "1", Name: "第一首", Artists: "测试", Duration: 3},
		{ID: "2", Name: "第二首", Artists: "测试", Duration: 3},
	}
	q.SetSongs(songs)
	q.SetCurrent(1)

	start := time.Now()
	if err := c.Play(songs[0]); err != nil {
		t.Fatalf("Play: %v", err)
	}
	t.Logf("play command took %v", time.Since(start))

	// The track must land in the cache as a complete file.
	path, ok := cache.Lookup(c.trackKey("1"))
	for end := time.Now().Add(2 * time.Second); !ok && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
		path, ok = cache.Lookup(c.trackKey("1"))
	}
	if !ok {
		t.Fatal("track was not cached")
	}
	if st, err := os.Stat(path); err != nil || st.Size() != int64(len(wav)) {
		t.Fatalf("cached file: %v size=%d want %d", err, st.Size(), len(wav))
	}
	if filepath.Base(path) != c.trackKey("1")+".mp3" {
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

	// Position must advance in step with wall time.
	before, _ := c.Status()
	time.Sleep(time.Second)
	after, _ := c.Status()
	ratio := after.Position - before.Position
	t.Logf("position advanced %.2fs in 1s wall time", ratio)
	if ratio < 0.7 || ratio > 1.35 {
		t.Errorf("playback clock runs at %.2fx real time, want ~1.0x", ratio)
	}

	// Pause/resume through the controller must reach the player (skipped on
	// Windows only for the ffplay fallback).
	if err := c.Pause(); err != nil {
		if pl.Name() == "mpv" {
			t.Fatal(err)
		}
		t.Logf("Pause not supported here: %v", err)
	} else {
		paused, _ := c.Status()
		if paused.Playing {
			t.Error("still playing after Pause")
		}
		if err := c.Resume(); err != nil {
			t.Fatalf("Resume: %v", err)
		}
	}

	// When the track ends the controller advances to the next queue entry.
	deadline = time.Now().Add(10 * time.Second)
	for {
		st, _ := c.Status()
		if st.Song != nil && st.Song.ID == "2" {
			if got := resolutions.Load(); got != 3 {
				t.Fatalf("expected one quality fallback and one lookup for the prefetched song, got %d", got)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("did not auto-advance to the next track (status %+v)", st)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

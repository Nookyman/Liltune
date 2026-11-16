package ncm

import (
	"context"
	"os"
	"testing"
	"time"

	"netease/internal/browser"
	"netease/internal/player"
)

// TestPlaybackHeadless exercises the full API playback path: search via the
// API server, resolve a song URL, and play it through the browser audio sink
// in headless Chrome. Skips when Chrome or the API server is unavailable.
func TestPlaybackHeadless(t *testing.T) {
	if !serverUp() {
		t.Skip("api server not running at 127.0.0.1:3000")
	}
	// Use whatever Chromium-family browser this machine has; NETEASE_CHROME
	// forces a specific binary.
	info, err := browser.Resolve("auto", os.Getenv("NETEASE_CHROME"))
	if err != nil {
		t.Skipf("no Chromium-family browser: %v", err)
	}
	t.Logf("browser: %s (%s)", info.Name, info.Path)
	dir, err := os.MkdirTemp("", "netease-playback")
	if err != nil {
		t.Fatalf("mktemp: %v", err)
	}
	defer func() {
		// Chrome shuts down asynchronously; retry removal until the profile
		// directory is fully released.
		for i := 0; i < 20; i++ {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
	}()
	mgr := browser.NewManager(info, true, dir, false)
	ctx, err := mgr.Start(context.Background())
	if err != nil {
		t.Fatalf("start browser: %v", err)
	}
	defer mgr.Close()

	q := player.NewQueue()
	c := NewController(mgr, "http://127.0.0.1:3000", "standard", "", false, q)
	c.SetContext(ctx)

	songs, err := c.Search("晴天")
	if err != nil || len(songs) == 0 {
		t.Fatalf("search: %v (n=%d)", err, len(songs))
	}
	q.SetSongs(songs)
	t.Logf("playing: %s - %s (id=%s)", songs[0].Name, songs[0].Artists, songs[0].ID)

	if err := c.Play(songs[0]); err != nil {
		t.Skipf("play unavailable (upstream/copyright/rate-limit): %v", err)
	}

	// Give the audio element time to buffer and start advancing.
	time.Sleep(3 * time.Second)

	st, err := c.Status()
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	t.Logf("status: playing=%v pos=%.2fs dur=%.2fs", st.Playing, st.Position, st.Duration)
	if !st.Playing {
		t.Errorf("expected playing=true")
	}
	if st.Position <= 0 {
		t.Errorf("expected position > 0 (audio should advance), got %.2f", st.Position)
	}

	// Pause / resume round-trip.
	if err := c.Pause(); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if st2, err := c.Status(); err == nil && st2.Playing {
		t.Errorf("expected paused after Pause(), got playing=true")
	}
	if err := c.Resume(); err != nil {
		t.Fatalf("resume: %v", err)
	}
}

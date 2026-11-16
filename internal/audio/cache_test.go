package audio

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// TestCacheGetDownloadsOnce verifies the cache downloads a track once, returns
// the same local file afterwards, and shares an in-flight download.
func TestCacheGetDownloadsOnce(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "audio/mpeg")
		time.Sleep(150 * time.Millisecond) // let concurrent callers overlap
		_, _ = w.Write([]byte("ID3-fake-audio-payload"))
	}))
	defer srv.Close()

	c, err := NewCache(t.TempDir())
	if err != nil {
		t.Fatalf("NewCache: %v", err)
	}

	var paths [2]string
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func(i int) {
			p, err := c.Get(context.Background(), "186016", srv.URL+"/song/186016.mp3?x=1")
			paths[i] = p
			errs <- err
		}(i)
	}
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("Get: %v", err)
		}
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Errorf("concurrent downloads: got %d requests, want 1", got)
	}
	if paths[0] != paths[1] || paths[0] == "" {
		t.Fatalf("paths differ: %q vs %q", paths[0], paths[1])
	}
	if filepath.Ext(paths[0]) != ".mp3" {
		t.Errorf("extension: got %q, want .mp3", filepath.Ext(paths[0]))
	}
	if b, err := os.ReadFile(paths[0]); err != nil || string(b) != "ID3-fake-audio-payload" {
		t.Fatalf("cached content wrong: %q (%v)", b, err)
	}
	if _, ok := c.Lookup("186016"); !ok {
		t.Error("Lookup should hit after Get")
	}

	// Second call must not re-download.
	if _, err := c.Get(context.Background(), "186016", srv.URL+"/song/186016.mp3"); err != nil {
		t.Fatalf("cached Get: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Errorf("cached Get re-downloaded: %d requests", got)
	}
	if _, ok := c.Lookup("186016"); !ok {
		t.Error("lookup failed")
	}
}

// TestCacheDisabled checks the disabled-cache path returns the remote URL.
func TestCacheDisabled(t *testing.T) {
	c, err := NewCache("")
	if err != nil {
		t.Fatalf("NewCache: %v", err)
	}
	got, err := c.Get(context.Background(), "1", "http://example.com/a.mp3")
	if err != nil || got != "http://example.com/a.mp3" {
		t.Fatalf("disabled cache: got %q, %v", got, err)
	}
}

// TestTrackExt covers the extension heuristics used for cache file names.
func TestTrackExt(t *testing.T) {
	cases := []struct{ url, ctype, want string }{
		{"http://m7.music.126.net/a/b.flac?x=1", "", ".flac"},
		{"http://m7.music.126.net/a/b.mp3", "", ".mp3"},
		{"http://x/y", "audio/mpeg", ".mp3"},
		{"http://x/y", "audio/x-flac", ".flac"},
		{"http://x/y", "audio/mp4", ".m4a"},
	}
	for _, c := range cases {
		if got := trackExt(c.url, c.ctype); got != c.want {
			t.Errorf("trackExt(%q,%q) = %q, want %q", c.url, c.ctype, got, c.want)
		}
	}
}

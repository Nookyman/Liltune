package audio

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Stream lets the native player and disk cache share one upstream transfer.
// The per-track loopback URL is private, short-lived and cannot select a target.
func (c *Cache) Stream(ctx context.Context, id, raw string) (string, <-chan struct{}, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	path := "/" + rand.Text() + trackExt(raw, "")
	ready := make(chan struct{})
	var once sync.Once
	client := *c.client
	client.Timeout = 0 // a long track or user pause can exceed the download timeout
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path || (r.Method != "GET" && r.Method != "HEAD") {
			http.NotFound(w, r)
			return
		}
		if local, ok := c.Lookup(id); ok {
			http.ServeFile(w, r, local)
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), r.Method, raw, nil)
		if err != nil {
			http.Error(w, "invalid source", 502)
			return
		}
		if v := r.Header.Get("Range"); v != "" {
			req.Header.Set("Range", v)
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 liltune-terminal")
		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, "stream unavailable", 502)
			return
		}
		defer resp.Body.Close()
		for _, k := range []string{"Accept-Ranges", "Content-Range", "Content-Length", "Content-Type"} {
			if v := resp.Header.Get(k); v != "" {
				w.Header().Set(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		if r.Method == "HEAD" {
			return
		}
		// Some players request bytes=0- even when reading the entire file.
		size := resp.ContentLength
		whole := resp.StatusCode == 200 || (resp.StatusCode == 206 && size > 0 && resp.Header.Get("Content-Range") == fmt.Sprintf("bytes 0-%d/%d", size-1, size))
		if !whole {
			_, _ = io.Copy(w, resp.Body)
			return
		}
		f, err := os.CreateTemp(c.dir, "stream-*.part")
		if err != nil {
			_, _ = io.Copy(w, resp.Body)
			return
		}
		defer os.Remove(f.Name())
		defer f.Close()
		// A full disk must not interrupt playback.
		sink := &optionalCache{file: f}
		n, err := io.Copy(io.MultiWriter(w, sink), resp.Body)
		if err != nil || n == 0 || (size >= 0 && n != size) {
			return
		}
		defer once.Do(func() { close(ready) })
		if f.Close() != nil || sink.failed || strings.HasPrefix(resp.Header.Get("Content-Type"), "text/") {
			return
		}
		final := filepath.Join(c.dir, safeName(id)+trackExt(raw, resp.Header.Get("Content-Type")))
		_ = os.Rename(f.Name(), final)
	})}
	go func() { _ = srv.Serve(ln) }()
	context.AfterFunc(ctx, func() { _ = srv.Close() })
	return "http://" + ln.Addr().String() + path, ready, nil
}

type optionalCache struct {
	file   *os.File
	failed bool
}

func (s *optionalCache) Write(b []byte) (int, error) {
	if !s.failed {
		_, err := s.file.Write(b)
		s.failed = err != nil
	}
	return len(b), nil
}

package audio

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// Pace the upstream and hold back its last block. Playback must receive data
// before EOF and the cache must not issue a second GET or expose partial data.
func TestStreamSharesTransfer(t *testing.T) {
	var hits atomic.Int32
	block := bytes.Repeat([]byte("abcd"), 8192)
	finish := make(chan struct{})
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Length", "65536")
		w.Header().Set("Content-Type", "audio/mpeg")
		for i := 0; i < len(block); i += 4096 {
			_, _ = w.Write(block[i : i+4096])
			w.(http.Flusher).Flush()
			time.Sleep(10 * time.Millisecond)
		}
		select {
		case <-finish:
			_, _ = w.Write(block)
		case <-r.Context().Done():
		}
	}))
	defer origin.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c, err := NewCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src, ready, err := c.Stream(ctx, "123", origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get(src)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b := make([]byte, 8192)
	if _, err := io.ReadFull(resp.Body, b); err != nil || !bytes.Equal(b, block[:8192]) {
		t.Fatal("first block", err)
	}
	if _, ok := c.Lookup("123"); ok {
		t.Fatal("published partial cache")
	}
	select {
	case <-ready:
		t.Fatal("prefetch started too early")
	default:
	}
	close(finish)
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("stream did not finish")
	}
	path, _ := c.Lookup("123")
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, bytes.Repeat(block, 2)) || hits.Load() != 1 {
		t.Fatalf("cache bytes=%d requests=%d err=%v", len(data), hits.Load(), err)
	}
}

func TestStreamRejectsIncompleteCache(t *testing.T) {
	for _, code := range []int{200, 206} {
		origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "8")
			if code == 206 {
				w.Header().Set("Content-Range", "bytes 8-15/16")
			}
			w.WriteHeader(code)
			if code == 206 {
				_, _ = w.Write([]byte("abcdefgh"))
			} else {
				_, _ = w.Write([]byte("bad"))
			}
		}))
		defer origin.Close()
		c, err := NewCache(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		src, _, err := c.Stream(t.Context(), "456", origin.URL)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.Get(src)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if _, ok := c.Lookup("456"); ok {
			t.Fatalf("cached incomplete response %d", code)
		}
	}
}

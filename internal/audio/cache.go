package audio

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// maxCacheBytes is the soft budget for the on-disk track cache; the oldest
// tracks are dropped past it.
const maxCacheBytes = 2 << 30 // 2 GiB

// Cache stores downloaded tracks so play starts from a complete local file
// (no network jitter mid-song) and repeat plays are instant.
type Cache struct {
	dir    string
	client *http.Client

	mu       sync.Mutex
	inflight map[string]*download
}

type download struct {
	done chan struct{}
	path string
	err  error
}

// NewCache prepares a cache rooted at dir. An empty dir disables caching.
func NewCache(dir string) (*Cache, error) {
	c := &Cache{
		dir:      dir,
		client:   &http.Client{Timeout: 3 * time.Minute},
		inflight: map[string]*download{},
	}
	if dir == "" {
		return c, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("audio cache: %w", err)
	}
	go c.prune()
	return c, nil
}

// Dir returns the cache directory (empty when caching is disabled).
func (c *Cache) Dir() string { return c.dir }

// Lookup returns the cached file for a song id when it is already downloaded.
func (c *Cache) Lookup(id string) (string, bool) {
	if c.dir == "" || id == "" {
		return "", false
	}
	matches, _ := filepath.Glob(filepath.Join(c.dir, safeName(id)+".*"))
	for _, m := range matches {
		if strings.HasSuffix(m, ".part") {
			continue
		}
		if st, err := os.Stat(m); err == nil && st.Size() > 0 {
			return m, true
		}
	}
	return "", false
}

// Get returns a local path for the song, downloading it when needed. An
// already-running download for the same id is shared instead of duplicated.
func (c *Cache) Get(ctx context.Context, id, rawURL string) (string, error) {
	if p, ok := c.Lookup(id); ok {
		return p, nil
	}
	if c.dir == "" {
		// Caching disabled: hand back the remote URL, the player streams it.
		return rawURL, nil
	}

	c.mu.Lock()
	if d, ok := c.inflight[id]; ok {
		c.mu.Unlock()
		select {
		case <-d.done:
			return d.path, d.err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	d := &download{done: make(chan struct{})}
	c.inflight[id] = d
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.inflight, id)
		c.mu.Unlock()
		close(d.done)
	}()

	d.path, d.err = c.download(ctx, id, rawURL)
	return d.path, d.err
}

// download fetches rawURL into <dir>/<id><ext>, atomically.
func (c *Cache) download(ctx context.Context, id, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) liltune-terminal")
	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download %s: %w", id, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: status %d", id, resp.StatusCode)
	}

	ext := trackExt(rawURL, resp.Header.Get("Content-Type"))
	final := filepath.Join(c.dir, safeName(id)+ext)
	part := final + ".part"

	f, err := os.Create(part)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(part)
		return "", fmt.Errorf("download %s: %w", id, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(part)
		return "", err
	}
	if err := os.Rename(part, final); err != nil {
		os.Remove(part)
		return "", err
	}
	return final, nil
}

// prune trims the cache to maxCacheBytes, oldest files first.
func (c *Cache) prune() {
	if c.dir == "" {
		return
	}
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	type item struct {
		name string
		size int64
		mod  time.Time
	}
	var items []item
	var total int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, item{e.Name(), info.Size(), info.ModTime()})
		total += info.Size()
	}
	if total <= maxCacheBytes {
		return
	}
	sort.Slice(items, func(i, j int) bool { return items[i].mod.Before(items[j].mod) })
	for _, it := range items {
		if total <= maxCacheBytes {
			return
		}
		if os.Remove(filepath.Join(c.dir, it.name)) == nil {
			total -= it.size
		}
	}
}

// trackExt guesses the file extension from the URL path, falling back to the
// response content type. The extension matters: players and probes rely on it.
func trackExt(rawURL, contentType string) string {
	if u, err := url.Parse(rawURL); err == nil {
		switch strings.ToLower(path.Ext(u.Path)) {
		case ".mp3", ".flac", ".m4a", ".aac", ".wav", ".ogg", ".opus":
			return strings.ToLower(path.Ext(u.Path))
		}
	}
	switch {
	case strings.Contains(contentType, "flac"):
		return ".flac"
	case strings.Contains(contentType, "mp4"), strings.Contains(contentType, "m4a"):
		return ".m4a"
	case strings.Contains(contentType, "aac"):
		return ".aac"
	case strings.Contains(contentType, "ogg"):
		return ".ogg"
	}
	return ".mp3"
}

// safeName keeps a song id usable as a file name.
func safeName(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '_' {
			b.WriteRune(r)
			continue
		}
		b.WriteRune('_')
	}
	name := b.String()
	if name == "" {
		return "track"
	}
	return name
}

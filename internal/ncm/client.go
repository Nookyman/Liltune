// Package ncm implements the API backend: it talks to a NetEaseCloudMusicApi
// (api-enhanced) server for search, song URLs, lyrics and login, and uses the
// browser only as an audio sink (an <audio> element) for playback.
package ncm

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Client is a minimal HTTP client for a NetEaseCloudMusicApi server. The
// server returns each module's `body` object directly as the JSON response,
// so responses are decoded per-endpoint without an outer wrapper.
type Client struct {
	baseURL string
	http    *http.Client

	mu      sync.Mutex
	cookie  string // persisted MUSIC_U session, passed back as ?cookie=
	session string // per-flow anonymous cookie (e.g. MUSIC_A for QR login)
}

// NewClient builds a Client for the given server address.
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 20 * time.Second},
	}
}

// Cookie returns the currently stored login cookie.
func (c *Client) Cookie() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cookie
}

// Session returns the per-flow anonymous cookie.
func (c *Client) Session() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session
}

// SetCookie stores the login cookie.
func (c *Client) SetCookie(cookie string) {
	c.mu.Lock()
	c.cookie = cookie
	c.mu.Unlock()
}

// SetSession stores an extra anonymous cookie for the current flow. The API
// server derives the QR unikey from the anonymous session, and reuses it for
// the whole session — a stale key is why scanning could appear to do nothing —
// so every login attempt gets its own session.
func (c *Client) SetSession(cookie string) {
	c.mu.Lock()
	c.session = cookie
	c.mu.Unlock()
}

// ClearSession drops the anonymous cookie.
func (c *Client) ClearSession() {
	c.mu.Lock()
	c.session = ""
	c.mu.Unlock()
}

// cookieParam joins the login and per-flow cookies into the ?cookie= value.
func (c *Client) cookieParam() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.cookie != "" && c.session != "":
		return strings.TrimSuffix(c.cookie, ";") + "; " + c.session
	case c.cookie != "":
		return c.cookie
	}
	return c.session
}

// Get performs a GET and returns the raw JSON body. The login cookie, when
// set, is attached as a query parameter (the standard way this API accepts
// credentials).
func (c *Client) Get(path string, q url.Values) ([]byte, error) {
	if q == nil {
		q = url.Values{}
	}
	if ck := c.cookieParam(); ck != "" {
		q.Set("cookie", ck)
	}
	u := c.baseURL + "/" + strings.TrimLeft(path, "/")
	if len(q) > 0 {
		u += "?" + q.Encode()
	}

	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("api request %s: %w", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("api %s returned status %d", path, resp.StatusCode)
	}
	return body, nil
}

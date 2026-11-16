package ncm

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"netease/internal/player"
)

// serverUp reports whether a NetEaseCloudMusicApi server is reachable on the
// default port. Integration tests skip when it is not running.
func serverUp() bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:3000", 2*time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// newTestController builds a controller with no browser (data-only methods).
func newTestController(t *testing.T) *Controller {
	t.Helper()
	if !serverUp() {
		t.Skip("api server not running at 127.0.0.1:3000")
	}
	return NewController(nil, "http://127.0.0.1:3000", "standard", "", false, player.NewQueue())
}

func TestSearch(t *testing.T) {
	c := newTestController(t)
	songs, err := c.Search("晴天")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(songs) == 0 {
		t.Fatal("no songs returned")
	}
	for i, s := range songs {
		if s.ID == "" || s.Name == "" {
			t.Errorf("song %d missing fields: %+v", i, s)
		}
	}
	t.Logf("got %d songs; first: %s - %s (%s)", len(songs), songs[0].Name, songs[0].Artists, songs[0].ID)

	if page, pages := c.SearchPageInfo(); page != 1 || pages < 1 {
		t.Errorf("page info: got page=%d pages=%d", page, pages)
	}
}

func TestLyrics(t *testing.T) {
	c := newTestController(t)
	songs, err := c.Search("晴天")
	if err != nil || len(songs) == 0 {
		t.Fatalf("search failed: %v (n=%d)", err, len(songs))
	}
	lines, err := c.Lyrics(songs[0])
	if err != nil {
		t.Fatalf("lyrics: %v", err)
	}
	if len(lines) == 0 {
		t.Fatal("no lyric lines")
	}
	// First lines are usually [00:00] credits with a timestamp.
	if lines[0].Text == "" {
		t.Error("first lyric line has empty text")
	}
	t.Logf("lyric lines: %d; first: %q", len(lines), lines[0].Text)
}

func TestSongURL(t *testing.T) {
	c := newTestController(t)
	u, err := c.songURL("186016") // 晴天 (copyright-restricted -> unblock fallback)
	if err != nil {
		t.Fatalf("songURL: %v", err)
	}
	if u == "" {
		t.Skip("no playable url returned (upstream may be rate-limited)")
	}
	if _, err := url.ParseRequestURI(u); err != nil || !(len(u) > 7 && (u[:7] == "http://" || u[:8] == "https://")) {
		t.Fatalf("bad url %q", u)
	}
	t.Logf("resolved url: %.80s...", u)
}

func TestLoginQR(t *testing.T) {
	c := newTestController(t)
	s, err := c.LoginQR()
	if err != nil {
		t.Fatalf("LoginQR: %v", err)
	}
	if s == "" {
		t.Fatal("empty QR")
	}
	// A fresh, unscanned unikey should poll as "waiting" (or "expired").
	status, err := c.PollQRLogin()
	if err != nil {
		t.Fatalf("PollQRLogin: %v", err)
	}
	if status != "waiting" && status != "scanned" && status != "expired" {
		t.Fatalf("unexpected status %q", status)
	}
	t.Logf("qr poll status: %s", status)
}

// TestQRLoginUsesFreshSession guards the "scan does nothing" bug: the API
// server derives the QR unikey from the anonymous session and keeps handing out
// the same (possibly expired) key, so every login attempt must use a new
// anonymous cookie or the QR is dead on arrival.
func TestQRLoginUsesFreshSession(t *testing.T) {
	var mu sync.Mutex
	var cookies, paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		cookies = append(cookies, r.URL.Query().Get("cookie"))
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/qr/key":
			_, _ = w.Write([]byte(`{"data":{"code":200,"unikey":"u1"},"code":200}`))
		case "/login/qr/create":
			_, _ = w.Write([]byte(`{"code":200,"data":{"qrurl":"https://music.163.com/login?codekey=u1&chainId=v1_x_web_login_1"}}`))
		default:
			_, _ = w.Write([]byte(`{"code":200}`))
		}
	}))
	defer srv.Close()

	c := NewController(nil, srv.URL, "standard", "", false, player.NewQueue())
	u1, err := c.LoginQR()
	if err != nil {
		t.Fatalf("LoginQR 1: %v", err)
	}
	if _, err := c.LoginQR(); err != nil {
		t.Fatalf("LoginQR 2: %v", err)
	}

	if u1 != "https://music.163.com/login?codekey=u1&chainId=v1_x_web_login_1" {
		t.Errorf("url = %q (want the server-provided chainId url)", u1)
	}

	mu.Lock()
	defer mu.Unlock()
	sessions := append([]string(nil), cookies...)
	if len(sessions) < 4 {
		t.Fatalf("expected key/create requests, got %v", paths)
	}
	for _, s := range sessions {
		if !strings.Contains(s, "MUSIC_A=") {
			t.Fatalf("request without an anonymous session: %q (cookies=%v)", s, sessions)
		}
	}
	if sessions[0] == sessions[2] {
		t.Errorf("two login attempts shared the same anonymous session: %v", sessions)
	}
}

func TestIsLoggedInWithoutCookie(t *testing.T) {
	c := newTestController(t)
	ok, err := c.IsLoggedIn()
	if err != nil {
		t.Fatalf("IsLoggedIn: %v", err)
	}
	if ok {
		t.Fatal("expected not logged in without a cookie")
	}
}

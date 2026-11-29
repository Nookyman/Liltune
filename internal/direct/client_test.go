package direct

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// newTestServer runs a local server that speaks the music.163.com public/weapi
// endpoints, and records what it saw so tests can assert the translation layer.
func newTestServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *[]string) {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.RequestURI()+" cookie="+r.Header.Get("Cookie"))
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func TestSearchTranslation(t *testing.T) {
	srv, seen := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/search/get" {
			t.Errorf("path = %s, want /api/search/get", r.URL.Path)
		}
		if r.URL.Query().Get("s") != "晴天" || r.URL.Query().Get("type") != "1" {
			t.Errorf("query = %v", r.URL.Query())
		}
		w.Write([]byte(`{"result":{"songs":[{"id":186016,"name":"晴天","ar":[{"name":"周杰伦"}],"al":{"name":"叶惠美"},"fee":0}],"songCount":1}}`))
	})

	c := NewClientForTest(srv.URL)
	body, err := c.Get("/cloudsearch", url.Values{"keywords": {"晴天"}, "limit": {"30"}, "offset": {"0"}})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !strings.Contains(string(body), `"id":186016`) {
		t.Errorf("body = %s", body)
	}
	if len(*seen) != 1 || !strings.HasPrefix((*seen)[0], "GET /api/search/get") {
		t.Errorf("seen = %v", *seen)
	}
}

func TestSongURLTranslation(t *testing.T) {
	srv, seen := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/weapi/song/enhance/player/url/v1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if err := r.ParseForm(); err != nil || r.Form.Get("params") == "" || r.Form.Get("encSecKey") == "" {
			t.Errorf("missing weapi form fields: %v", r.Form)
		}
		w.Write([]byte(`{"data":[{"id":186016,"url":"https://example.com/song.mp3"}]}`))
	})

	c := NewClientForTest(srv.URL)
	body, err := c.Get("/song/url/v1", url.Values{"id": {"186016"}, "level": {"standard"}})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !strings.Contains(string(body), "https://example.com/song.mp3") {
		t.Errorf("body = %s", body)
	}
	if len(*seen) != 1 || !strings.HasPrefix((*seen)[0], "POST /weapi/song/enhance/player/url/v1") {
		t.Errorf("seen = %v", *seen)
	}
}

func TestLoginStatusTranslation(t *testing.T) {
	srv, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"code":200,"account":{"id":123},"profile":{"nickname":"听歌的人"}}`))
	})

	c := NewClientForTest(srv.URL)
	body, err := c.Get("/login/status", nil)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	var resp struct {
		Data struct {
			Account json.RawMessage `json:"account"`
			Profile struct {
				Nickname string `json:"nickname"`
			} `json:"profile"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Data.Profile.Nickname != "听歌的人" {
		t.Errorf("nickname = %q", resp.Data.Profile.Nickname)
	}
	if strings.TrimSpace(string(resp.Data.Account)) == "null" || strings.TrimSpace(string(resp.Data.Account)) == "" {
		t.Errorf("account = %q, want a non-null value", resp.Data.Account)
	}
}

func TestCookieInjection(t *testing.T) {
	srv, seen := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"code":200}`))
	})

	c := NewClientForTest(srv.URL)
	c.SetCookie("MUSIC_U=abc123; __csrf=def456")
	if got := c.Cookie(); got != "MUSIC_U=abc123; __csrf=def456" {
		t.Errorf("Cookie() = %q", got)
	}
	if _, err := c.Get("/login/status", nil); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(*seen) != 1 {
		t.Fatalf("seen = %v", *seen)
	}
	if !strings.Contains((*seen)[0], "MUSIC_U=abc123") || !strings.Contains((*seen)[0], "__csrf=def456") {
		t.Errorf("cookie not sent: %v", (*seen)[0])
	}
}

func TestUnsupportedEndpoint(t *testing.T) {
	c := NewClientForTest("http://127.0.0.1:1")
	if _, err := c.Get("/nope", nil); err == nil || !strings.Contains(err.Error(), "unsupported endpoint") {
		t.Errorf("err = %v, want unsupported endpoint", err)
	}
}

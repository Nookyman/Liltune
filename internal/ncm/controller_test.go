package ncm

import (
	"net/url"
	"strings"
	"testing"

	"liltune/internal/model"
	"liltune/internal/player"
)

// newTestController builds a controller backed by a fake client whose handler
// returns canned responses.
func newTestController(handler func(path string, q url.Values) ([]byte, error)) *Controller {
	return NewController("standard", "", false, player.NewQueue(), &fakeClient{handler: handler})
}

func TestSearch(t *testing.T) {
	c := newTestController(func(path string, q url.Values) ([]byte, error) {
		if path != "/cloudsearch" {
			t.Errorf("path = %s, want /cloudsearch", path)
		}
		if q.Get("keywords") != "晴天" || q.Get("type") != "1" {
			t.Errorf("query = %v", q)
		}
		return []byte(`{"result":{"songs":[{"id":186016,"dt":123400,"name":"晴天","ar":[{"name":"周杰伦"}],"al":{"name":"叶惠美"},"fee":0}],"songCount":1}}`), nil
	})
	songs, err := c.Search("晴天")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(songs) != 1 || songs[0].ID != "186016" || songs[0].Name != "晴天" || songs[0].Artists != "周杰伦" {
		t.Fatalf("songs = %+v", songs)
	}
	if songs[0].Duration != 123.4 {
		t.Fatal(songs[0].Duration)
	}
	if songs[0].VIP {
		t.Error("fee 0 should not be VIP")
	}
	if page, pages := c.SearchPageInfo(); page != 1 || pages != 1 {
		t.Errorf("page info = %d/%d", page, pages)
	}
}

func TestLyrics(t *testing.T) {
	c := newTestController(func(path string, q url.Values) ([]byte, error) {
		if path == "/lyric" {
			return []byte(`{"lrc":{"lyric":"[00:00.00] 第一句\n[00:05.00] 第二句"}}`), nil
		}
		return []byte(`{"code":200}`), nil
	})
	lines, err := c.Lyrics(model.Song{ID: "1"})
	if err != nil {
		t.Fatalf("lyrics: %v", err)
	}
	if len(lines) != 2 || strings.TrimSpace(lines[0].Text) != "第一句" || strings.TrimSpace(lines[1].Text) != "第二句" {
		t.Fatalf("lines = %+v", lines)
	}
}

func TestSongURL(t *testing.T) {
	c := newTestController(func(path string, q url.Values) ([]byte, error) {
		if path != "/song/url/v1" {
			t.Errorf("path = %s", path)
		}
		if q.Get("id") != "186016" {
			t.Errorf("id = %s", q.Get("id"))
		}
		return []byte(`{"data":[{"url":"https://example.com/song.mp3"}]}`), nil
	})
	u, err := c.songURL("186016")
	if err != nil {
		t.Fatalf("songURL: %v", err)
	}
	if u != "https://example.com/song.mp3" {
		t.Fatalf("url = %q", u)
	}
}

func TestIsLoggedInWithoutCookie(t *testing.T) {
	c := newTestController(func(path string, q url.Values) ([]byte, error) {
		return []byte(`{"code":200}`), nil
	})
	ok, err := c.IsLoggedIn()
	if err != nil {
		t.Fatalf("IsLoggedIn: %v", err)
	}
	if ok {
		t.Fatal("expected not logged in without a cookie")
	}
}

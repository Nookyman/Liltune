package tui

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"liltune/internal/audio"
	"liltune/internal/config"
	"liltune/internal/core"
	"liltune/internal/model"
	"liltune/internal/ncm"
	"liltune/internal/player"
)

type lyricSource struct {
	tuiFakeClient
	slow    chan struct{}
	started chan struct{}
}

func (f *lyricSource) Get(path string, q url.Values) ([]byte, error) {
	if path == "/song/url/v1" {
		return []byte(`{"data":[{"url":"https://example.invalid/audio"}]}`), nil
	}
	if path == "/lyric" {
		if q.Get("id") == "1" {
			close(f.started)
			<-f.slow
			return []byte(`{"lrc":{"lyric":"[00:00]旧歌"}}`), nil
		}
		return []byte(`{"lrc":{"lyric":"[00:00]第一句\n[00:02]第二句"}}`), nil
	}
	return nil, nil
}

type lyricOutput struct {
	audio.Player
	pos float64
}

func (p *lyricOutput) Play(string, float64) error { return nil }
func (p *lyricOutput) Status() (audio.Status, error) {
	return audio.Status{Position: p.pos, Playing: true}, nil
}

func TestInlineLyrics(t *testing.T) {
	q := player.NewQueue()
	q.SetSongs([]model.Song{{ID: "1", Name: "慢歌"}, {ID: "2", Name: "新歌"}})
	src := &lyricSource{slow: make(chan struct{}), started: make(chan struct{})}
	ctrl := ncm.NewController("standard", "", false, q, src)
	sink := &lyricOutput{}
	ctrl.ConfigureAudio(sink, nil, false)
	eng := core.NewEngine(config.Default(), ctrl, q)
	m := New(eng)
	m.width, m.height = 100, 30
	m.page = PageSearch
	if _, err := eng.Cmds.Execute("/play 1"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-src.started:
	case <-time.After(time.Second):
		t.Fatal("no automatic lyrics")
	}
	if err := ctrl.Next(); err != nil {
		t.Fatal(err)
	}
	eng.Cmds.RefreshStatus()
	close(src.slow)
	for end := time.Now().Add(time.Second); len(eng.State.Lyrics()) == 0 && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	if m.page != PageSearch || eng.State.LyricVisible() {
		t.Fatal("unexpected full lyric view")
	}
	for i, page := range []Page{PageSearch, PagePlaylistSongs} {
		m.page = page
		sink.pos = float64(i * 2)
		eng.Cmds.RefreshStatus()
		got := ansi.Strip(m.View())
		lines := strings.Split(got, "\n")
		if len(lines) < 3 || !strings.Contains(lines[1], "新歌") || !strings.Contains(lines[2], []string{"第一句", "第二句"}[i]) || strings.Contains(got, "旧歌") {
			t.Fatal(got)
		}
	}
}

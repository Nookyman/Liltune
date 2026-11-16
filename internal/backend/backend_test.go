package backend

import (
	"testing"

	"netease/internal/audio"
	"netease/internal/browser"
	"netease/internal/config"
	"netease/internal/ncm"
	"netease/internal/player"
	"netease/internal/web"
)

func TestNewBrowserMode(t *testing.T) {
	cfg := config.Default()
	cfg.Backend.Mode = "browser"
	b, err := New(cfg, &browser.Manager{}, player.NewQueue(), "", "")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, ok := b.(*web.Controller); !ok {
		t.Fatalf("want *web.Controller, got %T", b)
	}
	if !b.NeedsBrowser() {
		t.Error("browser mode must report NeedsBrowser")
	}
}

// TestNewAPIModeBrowserSink pins the fallback path: with audio.player=browser
// the API backend keeps the <audio> sink, so it needs a browser.
func TestNewAPIModeBrowserSink(t *testing.T) {
	cfg := config.Default()
	cfg.Backend.Mode = "api"
	cfg.Backend.BaseURL = "http://127.0.0.1:3000"
	cfg.Backend.Player = "browser"
	b, err := New(cfg, &browser.Manager{}, player.NewQueue(), "", "")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, ok := b.(*ncm.Controller); !ok {
		t.Fatalf("want *ncm.Controller, got %T", b)
	}
	if !b.NeedsBrowser() {
		t.Error("browser sink must report NeedsBrowser")
	}
}

// TestNewAPIModeNativePlayer checks that a native player removes the browser
// requirement entirely (this is what lets Firefox-only machines run the app).
func TestNewAPIModeNativePlayer(t *testing.T) {
	if len(audio.Available()) == 0 {
		t.Skip("no native player installed (mpv/ffplay)")
	}
	cfg := config.Default()
	cfg.Backend.Mode = "api"
	cfg.Backend.BaseURL = "http://127.0.0.1:3000"
	cfg.Backend.Player = "auto"
	b, err := New(cfg, &browser.Manager{}, player.NewQueue(), "", t.TempDir())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if b.NeedsBrowser() {
		t.Fatal("native player must not require a browser")
	}
	_ = b.Close()
}

func TestNewUnknownMode(t *testing.T) {
	cfg := config.Default()
	cfg.Backend.Mode = "nonsense"
	if _, err := New(cfg, &browser.Manager{}, player.NewQueue(), "", ""); err == nil {
		t.Fatal("expected error for unknown mode")
	}
}

package core

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"netease/internal/browser"
	"netease/internal/config"
)

// TestMusicUCookieRead checks the browser-login detector: a MUSIC_U cookie set
// in the browser session must be picked up (this is what makes "/login" finish
// by itself once the user logs in inside the window).
func TestMusicUCookieRead(t *testing.T) {
	info, err := browser.Resolve("auto", os.Getenv("NETEASE_CHROME"))
	if err != nil {
		t.Skipf("no Chromium-family browser: %v", err)
	}
	mgr := browser.NewManager(info, true, browserTestProfileDir(t), false)
	if _, err := mgr.Start(context.Background()); err != nil {
		t.Skipf("cannot start browser: %v", err)
	}
	defer mgr.Close()

	e := &Engine{Cfg: config.Default(), Browser: mgr}

	if got := e.musicUCookie(); got != "" {
		t.Fatalf("fresh profile already has MUSIC_U: %q", got)
	}

	err = chromedp.Run(mgr.Context(), chromedp.ActionFunc(func(ctx context.Context) error {
		return network.SetCookie("MUSIC_U", "test-session-value").
			WithDomain(".music.163.com").
			WithPath("/").
			Do(ctx)
	}))
	if err != nil {
		t.Fatalf("set cookie: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		if got := e.musicUCookie(); got == "MUSIC_U=test-session-value" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("MUSIC_U not detected, last = %q", e.musicUCookie())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// browserTestProfileDir creates a Chrome profile directory whose cleanup
// retries, because Chrome flushes its profile asynchronously on shutdown and
// removing the dir immediately at test end can race and fail with
// "directory not empty".
func browserTestProfileDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "netease-browser-test-*")
	if err != nil {
		t.Fatalf("tempdir: %v", err)
	}
	t.Cleanup(func() {
		for i := 0; i < 40; i++ {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
	})
	return dir
}

// TestHasDisplayMatchesEnv documents the Linux display check.
func TestHasDisplayMatchesEnv(t *testing.T) {
	got := HasDisplay()
	want := true
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		want = os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
	}
	if got != want {
		t.Fatalf("HasDisplay() = %v, want %v", got, want)
	}
}

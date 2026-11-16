package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"netease/internal/backend"
	"netease/internal/browser"
	"netease/internal/config"
	"netease/internal/model"
	"netease/internal/player"
	"netease/internal/store"
)

// Engine is the composition root shared by the terminal UI and the HTTP API.
// It owns one browser session, one backend (browser automation or API) and one
// shared state.
type Engine struct {
	Cfg     *config.Config
	State   *StateManager
	Cmds    *CommandManager
	Queue   *player.Queue
	Backend backend.Backend
	Browser *browser.Manager
	Store   *store.Store

	taskCancel context.CancelFunc

	mu        sync.Mutex
	parentCtx context.Context
}

// NewEngine builds an Engine from configuration and a resolved browser.
// dataDir is the XDG data directory (browser profile + API cookie live under
// it), cacheDir the XDG cache directory (downloaded tracks). info may be nil in
// API mode when no Chromium-family browser is installed: a native audio player
// then handles playback and no browser is started.
func NewEngine(cfg *config.Config, info *browser.Info, dataDir, cacheDir string) (*Engine, error) {
	userDataDir := cfg.Browser.UserDataDir
	if userDataDir == "" {
		userDataDir = filepath.Join(dataDir, "browser")
	}

	mgr := browser.NewManager(info, cfg.Browser.Headless, userDataDir, cfg.Debug)
	state := NewStateManager()
	q := player.NewQueue()

	b, err := backend.New(cfg, mgr, q, dataDir, cacheDir)
	if err != nil {
		return nil, err
	}

	cmds := NewCommandManager(b, state, q)

	e := &Engine{
		Cfg:     cfg,
		State:   state,
		Cmds:    cmds,
		Queue:   q,
		Backend: b,
		Browser: mgr,
	}
	cmds.SetBrowserLogin(e.LoginViaBrowser)
	return e, nil
}

// SetStore attaches an optional persistent store and propagates it downstream.
func (e *Engine) SetStore(st *store.Store) {
	e.Store = st
	e.Cmds.SetStore(st)
}

// RestoreQueue reloads the persisted queue into shared state, if any.
func (e *Engine) RestoreQueue() {
	if e.Store == nil {
		return
	}
	v, ok, err := e.Store.Get("queue")
	if err != nil || !ok {
		return
	}
	var songs []model.Song
	if json.Unmarshal([]byte(v), &songs) == nil && len(songs) > 0 {
		e.Queue.SetSongs(songs)
		e.State.SetResults(songs)
	}
}

// Start launches the browser when the backend needs one, navigates to the
// startup URL, and begins the background status poller. In API mode with a
// native player the browser is never started.
func (e *Engine) Start(parent context.Context) error {
	e.mu.Lock()
	e.parentCtx = parent
	e.mu.Unlock()

	if e.Backend.NeedsBrowser() {
		if e.Browser.Info() == nil {
			return fmt.Errorf("backend mode %q needs a Chromium-family browser: %w",
				e.Cfg.Backend.Mode, browser.ErrNotFound)
		}
		if err := e.ensureBrowserLocked(); err != nil {
			return err
		}

		// The browser backend drives music.163.com directly; the API backend
		// only needs the browser as an audio sink and navigates lazily.
		if e.Cfg.Backend.Mode != "api" {
			if err := e.Browser.Navigate(e.Cfg.Browser.StartupURL); err != nil {
				return fmt.Errorf("navigate to %s: %w", e.Cfg.Browser.StartupURL, err)
			}
		}
	}

	taskCtx, cancel := context.WithCancel(parent)
	e.taskCancel = cancel
	// Reflect the persisted login immediately instead of waiting for the first
	// periodic refresh (~10s), which used to show "请先登录" to logged-in users.
	go e.Cmds.RefreshLogin()
	go NewTaskManager(e.Cmds).Run(taskCtx)
	return nil
}

// ensureBrowser starts the Chromium session if it is not running yet and binds
// it to the backend.
func (e *Engine) ensureBrowser() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.ensureBrowserLocked()
}

func (e *Engine) ensureBrowserLocked() error {
	if !e.Browser.Started() {
		parent := e.parentCtx
		if parent == nil {
			parent = context.Background()
		}
		cdpCtx, err := e.Browser.Start(parent)
		if err != nil {
			return fmt.Errorf("start browser: %w", err)
		}
		e.Backend.SetContext(cdpCtx)
		return nil
	}
	// Re-bind the backend to the current context: a login may have restarted
	// the browser (headless -> headed), in which case the backend still holds
	// the now-closed context. SetContext is cheap, so doing it every time is
	// harmless.
	e.Backend.SetContext(e.Browser.Context())
	return nil
}

// ErrNoDisplay reports that no graphical session is available, so a browser
// window cannot be shown (common over SSH or in a bare container).
var ErrNoDisplay = errors.New("当前没有图形界面（DISPLAY/WAYLAND_DISPLAY 未设置），无法弹出浏览器窗口")

// loginPageURL is where the browser login starts: the page offers the QR code
// (scannable with the NetEase app or WeChat), phone and e-mail tabs alike.
const loginPageURL = "https://music.163.com/login"

// HasDisplay reports whether a browser window could be shown on this machine.
func HasDisplay() bool {
	switch runtime.GOOS {
	case "windows", "darwin":
		return true
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

// LoginViaBrowser opens a visible browser window at the NetEase login page and
// waits until the user has signed in there — by scanning the page's QR code with
// the NetEase app or WeChat, or with a phone number/e-mail — then returns the
// resulting MUSIC_U cookie so the API backend can adopt the same session.
//
// Progress is published through the shared state so the TUI shows "browser
// opened, waiting for login (12s)" instead of appearing to do nothing.
func (e *Engine) LoginViaBrowser(ctx context.Context, timeout time.Duration) (string, error) {
	if e.Browser.Info() == nil {
		return "", browser.ErrNotFound
	}
	if !HasDisplay() {
		return "", ErrNoDisplay
	}
	// A browser login needs a window the user can see. SetHeadless(false) will
	// restart a headless session headed, preserving the user-data-dir (and thus
	// any existing login).
	if err := e.Browser.SetHeadless(false); err != nil {
		return "", fmt.Errorf("restart browser with a window: %w", err)
	}

	// Start the browser in the background so the TUI can keep reporting
	// progress: a cold Chrome start takes ~15s on a slow VM and used to look
	// like the app had frozen.
	began := time.Now()
	startCh := make(chan error, 1)
	go func() { startCh <- e.ensureBrowser() }()
waitStart:
	for {
		select {
		case err := <-startCh:
			if err != nil {
				return "", err
			}
			break waitStart
		case <-time.After(500 * time.Millisecond):
			e.State.SetMessage(fmt.Sprintf("正在启动浏览器… %ds（首次启动较慢，请稍等）", int(time.Since(began).Seconds())))
		}
	}

	e.State.SetMessage("浏览器已启动，正在打开登录页…")
	navCh := make(chan error, 1)
	go func() { navCh <- e.Browser.Navigate(loginPageURL) }()
	navigated := false

	deadline := time.Now().Add(timeout)
	for {
		if !navigated {
			select {
			case err := <-navCh:
				if err != nil {
					return "", fmt.Errorf("打开登录页失败: %w", err)
				}
				navigated = true
			default:
			}
		}
		if cookie := e.musicUCookie(); cookie != "" {
			e.State.SetMessage("浏览器已登录，正在导入会话…")
			return cookie, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("等待浏览器登录超时（%.0f 秒）：请确认浏览器窗口里已扫码/登录，或改用 /login qr、/login password", timeout.Seconds())
		}
		e.State.SetMessage(fmt.Sprintf("浏览器已打开：在窗口里扫码（App 或微信）或输入账号登录（已等待 %ds）", int(time.Since(began).Seconds())))
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// musicUCookie reads the MUSIC_U cookie from the running browser session.
func (e *Engine) musicUCookie() string {
	cdpCtx := e.Browser.Context()
	if cdpCtx == nil {
		return ""
	}
	var cookies []*network.Cookie
	err := chromedp.Run(cdpCtx, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		cookies, err = network.GetCookies().WithUrls([]string{"https://music.163.com/"}).Do(ctx)
		return err
	}))
	if err != nil {
		return ""
	}
	for _, ck := range cookies {
		if ck.Name == "MUSIC_U" && ck.Value != "" {
			return "MUSIC_U=" + ck.Value
		}
	}
	return ""
}

// Close shuts down the poller, the backend and the browser.
func (e *Engine) Close() {
	if e.taskCancel != nil {
		e.taskCancel()
	}
	if e.Backend != nil {
		_ = e.Backend.Close()
	}
	e.Browser.Close()
}

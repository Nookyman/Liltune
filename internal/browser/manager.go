package browser

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"

	cdpbrowser "github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// Manager launches and owns one Chromium-family browser session over CDP. It is
// used only to show the NetEase login page and read back the session cookie.
type Manager struct {
	mu       sync.Mutex
	info     *Info
	headless bool
	debug    bool

	userDataDir string
	parent      context.Context
	ctx         context.Context
	cancel      context.CancelFunc
}

// NewManager builds a Manager for the given browser and config.
func NewManager(info *Info, headless bool, userDataDir string, debug bool) *Manager {
	return &Manager{info: info, headless: headless, userDataDir: userDataDir, debug: debug}
}

// Start launches the browser and returns a chromedp context bound to it. A
// dedicated user-data-dir preserves the login session across runs.
func (m *Manager) Start(parent context.Context) (context.Context, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.startLocked(parent)
}

func (m *Manager) startLocked(parent context.Context) (context.Context, error) {
	if m.info == nil || m.info.Path == "" {
		return nil, ErrNotFound
	}
	if m.userDataDir == "" {
		m.userDataDir = filepath.Join(os.TempDir(), "netease-browser")
	}
	if err := os.MkdirAll(m.userDataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create user data dir: %w", err)
	}
	m.parent = parent

	opts := []chromedp.ExecAllocatorOption{
		chromedp.ExecPath(m.info.Path),
		chromedp.UserDataDir(m.userDataDir),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
	}
	if m.headless {
		opts = append(opts, chromedp.Flag("headless", "new"))
	} else {
		opts = append(opts, chromedp.WindowSize(1280, 900))
	}

	allocCtx, allocCancel := chromedp.NewExecAllocator(parent, opts...)

	logf := func(string, ...interface{}) {}
	if m.debug {
		logf = log.Printf
	}
	ctx, cancel := chromedp.NewContext(allocCtx, chromedp.WithLogf(logf))

	m.ctx = ctx
	m.cancel = func() {
		cancel()
		allocCancel()
	}
	return ctx, nil
}

// Info returns the resolved browser, or nil when none was found.
func (m *Manager) Info() *Info { return m.info }

// Context returns the active chromedp context, or nil before Start.
func (m *Manager) Context() context.Context {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ctx
}

// Navigate loads a URL in the browser's main frame.
func (m *Manager) Navigate(url string) error {
	m.mu.Lock()
	ctx := m.ctx
	m.mu.Unlock()
	if ctx == nil {
		return fmt.Errorf("browser not started")
	}
	return chromedp.Run(ctx, chromedp.Navigate(url))
}

// Cookies returns the cookies the browser currently holds for the given URLs.
func (m *Manager) Cookies(urls ...string) ([]*network.Cookie, error) {
	m.mu.Lock()
	ctx := m.ctx
	m.mu.Unlock()
	if ctx == nil {
		return nil, fmt.Errorf("browser not started")
	}
	var cookies []*network.Cookie
	err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		cookies, err = network.GetCookies().WithUrls(urls).Do(ctx)
		return err
	}))
	return cookies, err
}

// Close shuts the browser down. It sends a graceful Browser.close first so
// Chrome flushes cookies to the user-data-dir.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ctx != nil {
		_ = chromedp.Run(m.ctx, chromedp.ActionFunc(func(ctx context.Context) error {
			return cdpbrowser.Close().Do(ctx)
		}))
	}
	if m.cancel != nil {
		m.cancel()
	}
	m.ctx = nil
	m.cancel = nil
}

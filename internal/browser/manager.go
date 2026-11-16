package browser

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"

	cdpbrowser "github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"
)

// Manager launches and owns a Chromium-family browser session over CDP.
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

// Start launches the browser and returns a chromedp context bound to it.
// A dedicated user-data-dir preserves the login session across runs.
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
		// Hide the automation flag so the site behaves like a normal browser.
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		// Allow media autoplay without a prior user gesture.
		chromedp.Flag("autoplay-policy", "no-user-gesture-required"),
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
	}
	if m.headless {
		// The new headless mode keeps audio output working.
		opts = append(opts, chromedp.Flag("headless", "new"))
	} else {
		opts = append(opts, chromedp.WindowSize(1280, 900))
	}

	allocCtx, allocCancel := chromedp.NewExecAllocator(parent, opts...)

	// chromedp logs protocol-unmarshal noise by default (our cdproto predates
	// the newest Chrome CDP fields). Use a no-op logger unless debug is on.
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

// SetHeadless forces the headless flag. When the browser is already running in
// the other mode it is closed and relaunched, so /login browser can pop a real
// window even after a headless start (the user-data-dir keeps any session).
func (m *Manager) SetHeadless(v bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ctx == nil {
		m.headless = v
		return nil
	}
	if m.headless == v {
		return nil
	}
	m.headless = v
	parent := m.parent
	if parent == nil {
		parent = context.Background()
	}
	m.closeLocked()
	m.ctx = nil
	m.cancel = nil
	_, err := m.startLocked(parent)
	return err
}

// Headless reports the current headless flag.
func (m *Manager) Headless() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.headless
}

// Started reports whether a browser session is live.
func (m *Manager) Started() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ctx != nil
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

// Close shuts the browser down. It sends a graceful Browser.close first so
// Chrome flushes cookies (login session) to the user-data-dir.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeLocked()
	m.ctx = nil
	m.cancel = nil
}

func (m *Manager) closeLocked() {
	if m.ctx != nil {
		_ = chromedp.Run(m.ctx, chromedp.ActionFunc(func(ctx context.Context) error {
			return cdpbrowser.Close().Do(ctx)
		}))
	}
	if m.cancel != nil {
		m.cancel()
	}
}

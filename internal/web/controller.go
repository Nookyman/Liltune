// Package web automates the NetEase Cloud Music web player over chromedp/CDP.
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"netease/internal/browser"
	"netease/internal/model"
)

// chromedp contexts are NOT safe for concurrent Run calls: the shared Target and
// its event queue deadlock when the status poller and a command goroutine race.
// These timeouts bound individual CDP round-trips so a page that never fires its
// load event surfaces as an error instead of hanging the terminal.
const (
	navTimeout  = 20 * time.Second
	evalTimeout = 5 * time.Second
)

// Controller drives a single browser session against music.163.com.
type Controller struct {
	mgr   *browser.Manager
	ctx   context.Context
	debug bool

	httpClient *http.Client

	// mu serializes every chromedp.Run on this controller. The background
	// status poller and user commands share one chromedp context; running them
	// concurrently deadlocks the shared Target.
	mu sync.Mutex

	// lastResults caches the most recent search for /play <n>.
	lastResults []model.Song
	// currentID tracks the song we asked to play (status reads the rest from DOM).
	currentID string
	// currentPage tracks the last URL navigated to, to avoid re-navigating.
	currentPage string
	// qrKey holds the pending QR-login unikey, if a QR login is in progress.
	qrKey string
	// csrfToken caches the __csrf cookie value for weapi requests.
	csrfToken string
	// search pagination state.
	searchKeyword string
	searchOffset  int
	searchTotal   int
}

// NeedsBrowser reports that browser mode always drives the web player.
func (c *Controller) NeedsBrowser() bool { return true }

// Close releases backend resources; the browser session is owned by the engine.
func (c *Controller) Close() error { return nil }

// NewController creates a Controller bound to a browser Manager.
func NewController(mgr *browser.Manager, debug bool) *Controller {
	return &Controller{
		mgr:        mgr,
		debug:      debug,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

// SetContext binds the chromedp context (after browser Start).
func (c *Controller) SetContext(ctx context.Context) { c.ctx = ctx }

// LastResults returns the most recent search results.
func (c *Controller) LastResults() []model.Song { return c.lastResults }

func (c *Controller) run(actions ...chromedp.Action) error {
	return c.runTimeout(0, actions...)
}

// runTimeout runs chromedp actions while holding the controller mutex, so no two
// CDP operations (poller vs command) ever overlap. A non-zero timeout bounds the
// call so a navigation that never completes returns an error instead of hanging.
func (c *Controller) runTimeout(timeout time.Duration, actions ...chromedp.Action) error {
	if c.ctx == nil {
		return fmt.Errorf("browser not started")
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	ctx := c.ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(c.ctx, timeout)
		defer cancel()
	}
	return chromedp.Run(ctx, actions...)
}

// eval runs a JS function body (statements ending in a `return`) and
// JSON-unmarshals the returned value into out.
func (c *Controller) eval(body string, out any) error {
	if out == nil {
		return nil
	}
	var raw string
	if err := c.runTimeout(evalTimeout, chromedp.Evaluate(jsJSON(jsPrelude+body), &raw)); err != nil {
		return err
	}
	if raw == "" || raw == "null" || raw == "undefined" {
		return fmt.Errorf("empty JS result")
	}
	return json.Unmarshal([]byte(raw), out)
}

func jsJSON(body string) string {
	return "JSON.stringify((function(){" + body + "})())"
}

func (c *Controller) navigate(url string) error {
	c.currentPage = url
	return c.runTimeout(navTimeout, chromedp.Navigate(url))
}

func (c *Controller) wait(d time.Duration) error {
	return c.run(chromedp.Sleep(d))
}

// IsLoggedIn reports whether the MUSIC_U session cookie is present. Cookies are
// queried explicitly for music.163.com so the check is independent of whatever
// page the browser happens to be on.
func (c *Controller) IsLoggedIn() (bool, error) {
	var cookies []*network.Cookie
	err := c.run(chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		cookies, err = network.GetCookies().WithUrls([]string{"https://music.163.com/"}).Do(ctx)
		return err
	}))
	if err != nil {
		return false, err
	}
	for _, ck := range cookies {
		if ck.Name == "MUSIC_U" && ck.Value != "" {
			return true, nil
		}
	}
	return false, nil
}

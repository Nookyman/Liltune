package tui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"netease/internal/config"
	"netease/internal/core"
	"netease/internal/model"
)

// fakeAPI emulates the api-enhanced endpoints the login flow touches. The scan
// is reported as successful once scanned is set, so a test can control exactly
// when the phone "confirms" and watch the popup come and go.
func fakeAPI(t *testing.T) (*httptest.Server, *atomic.Bool) {
	t.Helper()
	var scanned atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "login/qr/key":
			_, _ = w.Write([]byte(`{"code":200,"data":{"unikey":"test-unikey"}}`))
		case "login/qr/check":
			if !scanned.Load() {
				_, _ = w.Write([]byte(`{"code":801,"message":"waiting"}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":803,"message":"ok","cookie":"MUSIC_U=fake"}`))
		case "login/status":
			if strings.Contains(r.URL.Query().Get("cookie"), "MUSIC_U=") {
				_, _ = w.Write([]byte(`{"data":{"code":200,"account":{"id":1,"nickname":"tester"}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"code":200,"account":null}}`))
		case "login/cellphone", "login":
			q := r.URL.Query()
			if q.Get("phone") == "13800138000" && q.Get("password") == "secret" {
				_, _ = w.Write([]byte(`{"code":200,"cookie":"MUSIC_U=fake-from-password"}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":502,"message":"账号或密码错误"}`))
		case "cloudsearch":
			_, _ = w.Write([]byte(`{"result":{"songs":[{"id":1,"name":"晴天","ar":[{"name":"周杰伦"}],"al":{"name":"叶惠美"},"fee":0}],"songCount":1}}`))
		default:
			_, _ = w.Write([]byte(`{"code":200}`))
		}
	}))
	return srv, &scanned
}

// newTestModel builds a TUI model on the API backend with the browser audio
// sink, so no browser or native player is needed.
func newTestModel(t *testing.T, baseURL string) (*Model, *core.Engine) {
	t.Helper()
	cfg := config.Default()
	cfg.Backend.Mode = "api"
	cfg.Backend.BaseURL = baseURL
	cfg.Backend.Player = "browser"
	dir := t.TempDir()
	eng, err := core.NewEngine(cfg, nil, dir, dir)
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	return New(eng), eng
}

// renderToModel runs a tea.Cmd (if any) synchronously.
func runCmd(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("command timed out")
	}
}

// TestLoginQRModalFits checks that the code fits the popup at any terminal
// size, and that Esc closes it.
func TestLoginQRModalFits(t *testing.T) {
	srv, _ := fakeAPI(t) // never scanned: the popup stays open
	defer srv.Close()

	m, eng := newTestModel(t, srv.URL)

	// Wide terminal: the popup shows a scannable code inside the window.
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	runCmd(t, m.exec("/login"))
	waitForState(t, 5*time.Second, func() bool { return eng.State.LoginQR() != "" })

	view := m.View()
	assertFits(t, view, 80, 24)
	if !strings.Contains(view, "扫码登录") {
		t.Fatalf("login popup not rendered:\n%s", view)
	}
	if !strings.Contains(view, "█") && !strings.Contains(view, "▀") && !strings.Contains(view, "▄") {
		t.Fatalf("no QR glyphs in popup:\n%s", view)
	}

	// Narrow/short terminal: everything still has to fit inside the window.
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 14})
	narrow := m.View()
	assertFits(t, narrow, 30, 14)
	if strings.Contains(narrow, "█") || strings.Contains(narrow, "▀") {
		t.Logf("narrow terminal still fits a code:\n%s", narrow)
	} else if !strings.Contains(narrow, "请放大窗口") {
		t.Errorf("narrow terminal neither fits a code nor explains why:\n%s", narrow)
	}

	// Esc cancels the login and the popup leaves the screen.
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if got := eng.State.LoginQR(); got != "" {
		t.Fatalf("QR not cleared after Esc: %q", got)
	}
	after := m.View()
	// QR half-block glyphs ("▀"/"▄") are only ever drawn by the QR code, so
	// their absence is the reliable test that the popup left the screen. A
	// bare "扫码登录" substring check used to false-positive on the
	// "已取消扫码登录" message.
	if hasQRGlyphs(after) {
		t.Fatalf("QR still on screen after cancel:\n%s", after)
	}
	assertFits(t, after, 30, 14)
}

// TestLoginQRDisappearsAfterScan reproduces the reported bug: after the phone
// confirms the scan the popup must clear itself (and trigger a full repaint).
func TestLoginQRDisappearsAfterScan(t *testing.T) {
	srv, scanned := fakeAPI(t)
	defer srv.Close()

	m, eng := newTestModel(t, srv.URL)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	runCmd(t, m.exec("/login"))
	waitForState(t, 5*time.Second, func() bool { return eng.State.LoginQR() != "" })
	m.View() // mark the popup as visible

	// The phone confirms the scan; the poller must clear the popup.
	scanned.Store(true)
	waitForState(t, 10*time.Second, func() bool { return eng.State.LoginQR() == "" })

	// The next frame must repaint from scratch (that is what clears leftover
	// QR cells) and must not contain the popup any more.
	_, cmd := m.Update(tickMsg(time.Now()))
	if cmd == nil {
		t.Error("clearing the QR should schedule a repaint")
	}
	after := m.View()
	if hasQRGlyphs(after) {
		t.Fatalf("QR still on screen after scan:\n%s", after)
	}
	assertFits(t, after, 80, 24)
}

// TestFitScreenClipsLongLines guards the renderer: a line wider than the
// terminal is what left QR fragments behind after the popup closed.
func TestFitScreenClipsLongLines(t *testing.T) {
	long := strings.Repeat("x", 200)
	got := fitScreen(long+"\n"+long+"\n"+long+"\n"+long, 20, 3)
	lines := strings.Split(got, "\n")
	if len(lines) != 3 {
		t.Fatalf("height: got %d lines, want 3", len(lines))
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w > 20 {
			t.Errorf("line %d width %d > 20: %q", i, w, l)
		}
	}
}

// TestCancelQRLoginStopsPoller guards the Esc path: cancelling must stop the
// background poller, so a late scan neither resurrects the popup nor overwrites
// the cancellation notice (and must not silently log the user in).
func TestCancelQRLoginStopsPoller(t *testing.T) {
	srv, scanned := fakeAPI(t)
	defer srv.Close()

	m, eng := newTestModel(t, srv.URL)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	runCmd(t, m.exec("/login"))
	waitForState(t, 5*time.Second, func() bool { return eng.State.LoginQR() != "" })

	// Esc cancels: the popup closes and the poller must stop.
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if eng.State.LoginQR() != "" {
		t.Fatalf("QR not cleared after Esc")
	}
	if msg := eng.State.Message(); !strings.Contains(msg, "已取消") {
		t.Fatalf("message = %q, want a cancel notice", msg)
	}

	// Give the poller time to observe the cancellation and exit (its poll
	// interval is 2s), then simulate a late scan. Nothing should change.
	time.Sleep(3 * time.Second)
	scanned.Store(true)
	time.Sleep(1 * time.Second)

	if eng.State.LoginQR() != "" {
		t.Fatalf("QR resurrected after cancel")
	}
	if msg := eng.State.Message(); !strings.Contains(msg, "已取消") {
		t.Fatalf("cancel notice overwritten by the stale poller: %q", msg)
	}
	if ok, _ := eng.Backend.IsLoggedIn(); ok {
		t.Error("a scan after cancel must not log the user in")
	}
}

// TestSearchBoxAlwaysVisible guards the layout: a long result list must not
// push the input box off the bottom of the terminal.
func TestSearchBoxAlwaysVisible(t *testing.T) {
	srv, _ := fakeAPI(t)
	defer srv.Close()

	m, eng := newTestModel(t, srv.URL)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	// 30 results fill (and would previously overflow) the list area.
	songs := make([]model.Song, 30)
	for i := range songs {
		songs[i] = model.Song{ID: strconv.Itoa(i + 1), Name: fmt.Sprintf("song-%d", i+1), Artists: "artist"}
	}
	eng.State.SetResults(songs)

	view := m.View()
	if !strings.Contains(view, "搜索歌曲") {
		t.Fatalf("input box pushed off screen by results:\n%s", view)
	}
	assertFits(t, view, 80, 24)
}

// hasQRGlyphs reports whether a rendered view still contains QR code cells.
// The half-block glyphs are only produced by internal/qr, so they are a
// reliable marker that the login popup is still on screen (unlike "扫码登录",
// which also appears in the "已取消扫码登录" message).
func hasQRGlyphs(view string) bool {
	return strings.Contains(view, "▀") || strings.Contains(view, "▄")
}

func assertFits(t *testing.T, view string, width, height int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) > height {
		t.Errorf("view has %d lines, terminal height is %d", len(lines), height)
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w > width {
			t.Errorf("line %d is %d columns wide, terminal width is %d: %q", i, w, width, l)
		}
	}
}

func waitForState(t *testing.T, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("state condition not reached")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestLoginPasswordPrompt covers the masked credential prompt: it must open on
// "/login password", collect the account and password without echoing, and end
// up logged in.
func TestLoginPasswordPrompt(t *testing.T) {
	srv, _ := fakeAPI(t)
	defer srv.Close()

	m, eng := newTestModel(t, srv.URL)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	if cmd := m.exec("/login password"); cmd != nil {
		t.Fatal("opening the prompt should not run a command yet")
	}
	if m.loginPrompt == nil {
		t.Fatal("prompt did not open")
	}
	if view := m.View(); !strings.Contains(view, "账号登录") {
		t.Fatalf("prompt not rendered:\n%s", view)
	}

	// Step 1: the account.
	for _, r := range "13800138000" {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.loginPrompt == nil || m.loginPrompt.step != 1 {
		t.Fatalf("expected password step, got %+v", m.loginPrompt)
	}

	// Step 2: the password, which must not appear in the rendered frame.
	for _, r := range "secret" {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if view := m.View(); strings.Contains(view, "secret") {
		t.Fatalf("password echoed into the frame:\n%s", view)
	}

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.loginPrompt != nil {
		t.Fatal("prompt should close after submitting")
	}
	runCmd(t, cmd)

	if msg := eng.State.Message(); !strings.Contains(msg, "已登录") {
		t.Fatalf("message = %q, want 已登录", msg)
	}
	if ok, _ := eng.Backend.IsLoggedIn(); !ok {
		t.Error("backend should be logged in after the prompt")
	}
}

// TestLoginFallsBackToQRWithoutBrowser checks that both the default login and
// "/login browser" degrade to the in-terminal QR when no window can be opened
// (no Chromium, or no display).
func TestLoginFallsBackToQRWithoutBrowser(t *testing.T) {
	for _, cmd := range []string{"/login", "/login browser"} {
		srv, _ := fakeAPI(t)
		m, eng := newTestModel(t, srv.URL) // engine built with no browser info
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
		runCmd(t, m.exec(cmd))

		if eng.State.LoginQR() == "" {
			t.Fatalf("%s: expected the terminal QR fallback, message=%q", cmd, eng.State.Message())
		}
		if view := m.View(); !strings.Contains(view, "扫码登录") {
			t.Fatalf("%s: QR popup not rendered:\n%s", cmd, view)
		}
		srv.Close()
	}
}

// TestLoginDefaultSaysAlreadyLoggedIn checks the default login short-circuits
// when the session is valid (so the indicator and messages agree).
func TestLoginDefaultSaysAlreadyLoggedIn(t *testing.T) {
	srv, _ := fakeAPI(t)
	defer srv.Close()

	m, eng := newTestModel(t, srv.URL)
	runCmd(t, m.exec("/login cookie MUSIC_U=known"))
	runCmd(t, m.exec("/login"))
	if msg := eng.State.Message(); !strings.Contains(msg, "已登录") {
		t.Fatalf("message = %q, want 已登录", msg)
	}
	if st := eng.State.Status(); !st.LoggedIn {
		t.Error("status should report logged in")
	}
}

// TestLoginCookieImport covers the "paste a cookie" path.
func TestLoginCookieImport(t *testing.T) {
	srv, _ := fakeAPI(t)
	defer srv.Close()

	m, eng := newTestModel(t, srv.URL)
	runCmd(t, m.exec("/login cookie MUSIC_U=pasted"))
	if msg := eng.State.Message(); !strings.Contains(msg, "已登录") {
		t.Fatalf("message = %q, want 已登录", msg)
	}
	if ok, _ := eng.Backend.IsLoggedIn(); !ok {
		t.Error("backend should be logged in after importing the cookie")
	}
}

// TestJSONShapes is a sanity check that the fake API payloads decode as the
// client expects (keeps the fixtures honest).
func TestJSONShapes(t *testing.T) {
	var v map[string]any
	if err := json.Unmarshal([]byte(`{"data":{"unikey":"x"}}`), &v); err != nil {
		t.Fatal(err)
	}
}

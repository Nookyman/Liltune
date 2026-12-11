package tui

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"liltune/internal/config"
	"liltune/internal/core"
	"liltune/internal/model"
	"liltune/internal/ncm"
	"liltune/internal/player"
)

// tuiFakeClient emulates the music-source endpoints the login flow touches.
type tuiFakeClient struct {
	cookie string
}

func (f *tuiFakeClient) Get(path string, q url.Values) ([]byte, error) {
	switch path {
	case "/login/status":
		if strings.Contains(f.cookie, "MUSIC_U=") {
			return []byte(`{"data":{"account":{"id":1},"profile":{"nickname":"tester"}}}`), nil
		}
		return []byte(`{"data":{"account":null,"profile":null}}`), nil
	case "/login/cellphone", "/login":
		acct := q.Get("phone")
		if acct == "" {
			acct = q.Get("email")
		}
		if acct == "13800138000" {
			return []byte(`{"code":200,"cookie":"MUSIC_U=fake-from-password"}`), nil
		}
		return []byte(`{"code":502,"message":"账号或密码错误"}`), nil
	case "/cloudsearch":
		return []byte(`{"result":{"songs":[{"id":1,"name":"晴天","ar":[{"name":"周杰伦"}],"al":{"name":"叶惠美"},"fee":0}],"songCount":1}}`), nil
	}
	return []byte(`{"code":200}`), nil
}

func (f *tuiFakeClient) Cookie() string     { return f.cookie }
func (f *tuiFakeClient) SetCookie(c string) { f.cookie = c }

// testEnv wires a TUI model to a controller backed by the fake client, so login
// flows can be exercised without a browser, a native player or the network.
type testEnv struct {
	model *Model
	eng   *core.Engine
	cli   *tuiFakeClient
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	cfg := config.Default()
	queue := player.NewQueue()
	cli := &tuiFakeClient{}
	ctrl := ncm.NewController(cfg.Backend.Level, "", false, queue, cli)
	eng := core.NewEngine(cfg, ctrl, queue)
	return &testEnv{model: New(eng), eng: eng, cli: cli}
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

// TestFitScreenClipsLongLines guards the renderer: a line wider than the
// terminal must be clipped.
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

// TestSearchBoxAlwaysVisible guards the layout: a long result list must not
// push the input box off the bottom of the terminal.
func TestSearchBoxAlwaysVisible(t *testing.T) {
	env := newTestEnv(t)
	m, eng := env.model, env.eng
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.page = PageSearch

	// 30 results fill (and would previously overflow) the list area.
	songs := make([]model.Song, 30)
	for i := range songs {
		songs[i] = model.Song{ID: strconv.Itoa(i + 1), Name: fmt.Sprintf("song-%d", i+1), Artists: "artist"}
	}
	eng.State.SetResults(songs)

	view := m.View()
	if !strings.Contains(view, "输入歌名") {
		t.Fatalf("input box pushed off screen by results:\n%s", view)
	}
	assertFits(t, view, 80, 24)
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
	env := newTestEnv(t)
	m, eng := env.model, env.eng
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
	if ok, _ := eng.Ctrl.IsLoggedIn(); !ok {
		t.Error("controller should be logged in after the prompt")
	}
}

// TestLoginDefaultSaysAlreadyLoggedIn checks the default login short-circuits
// when the session is valid.
func TestLoginDefaultSaysAlreadyLoggedIn(t *testing.T) {
	env := newTestEnv(t)
	m, eng := env.model, env.eng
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
	env := newTestEnv(t)
	m, eng := env.model, env.eng
	runCmd(t, m.exec("/login cookie MUSIC_U=pasted"))
	if msg := eng.State.Message(); !strings.Contains(msg, "已登录") {
		t.Fatalf("message = %q, want 已登录", msg)
	}
	if ok, _ := eng.Ctrl.IsLoggedIn(); !ok {
		t.Error("controller should be logged in after importing the cookie")
	}
}

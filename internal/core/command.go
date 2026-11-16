package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"netease/internal/backend"
	"netease/internal/browser"
	"netease/internal/model"
	"netease/internal/player"
	"netease/internal/store"
)

// ErrQuit signals that the user asked to exit the session.
var ErrQuit = errors.New("quit")

// CommandManager parses slash commands and executes them against the backend
// (browser automation or API), updating shared state as it goes.
type CommandManager struct {
	b     backend.Backend
	state *StateManager
	queue *player.Queue
	store *store.Store

	// browserLogin opens a browser window for the user to sign in and returns
	// the resulting cookie. Set by the engine; nil disables /login browser.
	browserLogin func(ctx context.Context, timeout time.Duration) (string, error)

	// qrGen tracks the active terminal-QR login attempt. Each new attempt (and
	// each cancel / competing login) bumps it, so a stale background poller can
	// recognise it has been superseded and stop instead of resurrecting a closed
	// popup or overwriting a later message.
	qrGen atomic.Uint64
}

// NewCommandManager wires a command manager to its collaborators.
func NewCommandManager(b backend.Backend, s *StateManager, q *player.Queue) *CommandManager {
	return &CommandManager{b: b, state: s, queue: q}
}

// Execute parses and runs a slash command, returning a user-facing message.
func (m *CommandManager) Execute(line string) (string, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", nil
	}
	if !strings.HasPrefix(line, "/") {
		return "", fmt.Errorf("unknown input %q (commands start with /, try /help)", line)
	}

	parts := strings.Fields(line)
	cmd := strings.ToLower(parts[0])
	args := parts[1:]

	var (
		msg string
		err error
	)
	switch cmd {
	case "/help":
		msg, err = helpText, nil
	case "/login":
		msg, err = m.cmdLogin(args)
	case "/search":
		msg, err = m.cmdSearch(args)
	case "/more", "/nextpage", "/next-page":
		msg, err = m.cmdMore()
	case "/prevpage", "/prev-page":
		msg, err = m.cmdPrevPage()
	case "/play":
		msg, err = m.cmdPlay(args)
	case "/pause":
		err = m.b.Pause()
	case "/resume":
		err = m.b.Resume()
	case "/stop":
		err = m.b.Pause()
	case "/next":
		err = m.b.Next()
	case "/previous", "/prev":
		err = m.b.Previous()
	case "/mode":
		msg, err = m.cmdMode(args)
	case "/add":
		msg, err = m.cmdAdd(args)
	case "/playlist", "/queue":
		msg, err = m.cmdPlaylist()
	case "/lyric":
		msg, err = m.cmdLyric()
	case "/status":
		msg, err = m.cmdStatus()
	case "/quit", "/exit":
		return "", ErrQuit
	default:
		err = fmt.Errorf("unknown command %q (try /help)", cmd)
	}

	if err != nil {
		m.state.SetMessage("error: " + err.Error())
		return msg, err
	}
	if msg != "" {
		m.state.SetMessage(msg)
	}
	return msg, nil
}

// SetBrowserLogin installs the browser-login flow (see Engine.LoginViaBrowser).
func (m *CommandManager) SetBrowserLogin(fn func(ctx context.Context, timeout time.Duration) (string, error)) {
	m.browserLogin = fn
}

// SetStore attaches an optional persistent store.
func (m *CommandManager) SetStore(st *store.Store) { m.store = st }

// saveQueue persists the current queue (best-effort, ignored on error).
func (m *CommandManager) saveQueue() {
	if m.store == nil {
		return
	}
	data, err := json.Marshal(m.queue.List())
	if err != nil {
		return
	}
	_ = m.store.Set("queue", string(data))
}

// RefreshStatus reads the real web state and updates shared state. Errors are
// ignored here so the poller never dies on a transient DOM hiccup.
func (m *CommandManager) RefreshStatus() {
	st, err := m.b.Status()
	if err != nil {
		return
	}
	if cur, ok := m.queue.Current(); ok && st.Song != nil && st.Song.ID == "" {
		st.Song.ID = cur.ID
	}
	// Preserve the login flag and account name: RefreshLogin updates them
	// separately, and Status() doesn't carry them (so they would otherwise be
	// reset on every poll).
	prev := m.state.Status()
	st.LoggedIn = prev.LoggedIn
	st.Account = prev.Account
	if st.LoggedIn && st.Account == "" {
		if namer, ok := m.b.(backend.AccountNamer); ok {
			st.Account = namer.AccountName()
		}
	}
	m.state.SetStatus(st)
}

// RefreshLogin updates the logged-in flag from the session cookie.
func (m *CommandManager) RefreshLogin() {
	ok, err := m.b.IsLoggedIn()
	if err != nil {
		return
	}
	st := m.state.Status()
	st.LoggedIn = ok
	st.Account = ""
	if ok {
		if namer, isNamer := m.b.(backend.AccountNamer); isNamer {
			st.Account = namer.AccountName()
		}
	}
	m.state.SetStatus(st)
}

func (m *CommandManager) cmdLogin(args []string) (string, error) {
	if len(args) == 0 {
		// Default: open a real browser at the NetEase login page so the user can
		// scan with the NetEase app or WeChat (or type a password). Falls back to
		// the in-terminal QR when no window can be shown.
		return m.loginBrowser()
	}
	switch strings.ToLower(args[0]) {
	case "qr", "code", "scan", "二维码":
		return m.loginQR()
	case "password", "pwd", "账号", "密码":
		if len(args) < 3 {
			return "", fmt.Errorf("用法: /login password <账号> <密码>（在终端里直接输入 /login password 会弹出输入框，密码不会回显、也不会进 shell 历史）")
		}
		return m.loginPassword(args[1], args[2])
	case "browser", "web", "浏览器":
		return m.loginBrowser()
	case "cookie", "导入":
		if len(args) < 2 {
			return "", fmt.Errorf("用法: /login cookie MUSIC_U=xxxx（从浏览器 DevTools → Application → Cookies → music.163.com 复制）")
		}
		return m.loginCookie(strings.Join(args[1:], " "))
	default:
		// Backwards compatible: /login <account> <password>
		if len(args) >= 2 {
			return m.loginPassword(args[0], args[1])
		}
		return "", fmt.Errorf("未知的登录方式 %q（可选: /login [qr|password|browser|cookie]）", args[0])
	}
}

// loginQR starts the QR login flow (NetEase app or WeChat scan).
func (m *CommandManager) loginQR() (string, error) {
	// Already logged in -> don't show a QR again.
	if ok, err := m.b.IsLoggedIn(); err == nil && ok {
		m.RefreshLogin()
		return "已登录", nil
	}
	qrURL, err := m.b.LoginQR()
	if err != nil {
		return "", err
	}
	m.state.SetLoginQR(qrURL)
	gen := m.qrGen.Add(1)
	go m.pollQRLogin(gen)
	// Navigate the browser away from its own login page so only the terminal
	// QR is shown (avoids two different QR codes).
	go func() { _ = m.b.ReloadHome() }()
	return "请用网易云音乐 App 或微信扫码登录", nil
}

// loginPassword signs in with an account + password (phone or e-mail).
func (m *CommandManager) loginPassword(account, password string) (string, error) {
	if strings.TrimSpace(account) == "" || password == "" {
		return "", fmt.Errorf("账号和密码都不能为空")
	}
	if err := m.b.LoginPassword(account, password); err != nil {
		return "", err
	}
	m.qrGen.Add(1) // stop any in-flight QR poller
	m.state.SetLoginQR("")
	m.RefreshLogin()
	if ok, _ := m.b.IsLoggedIn(); !ok {
		return "", fmt.Errorf("账号密码已提交，但会话没有生效（可能需要手机验证码或密码错误）")
	}
	return "已登录 ✓", nil
}

// LoginPassword lets the UI submit credentials collected with a masked prompt,
// so the password never travels through the command line.
func (m *CommandManager) LoginPassword(account, password string) (string, error) {
	return m.loginPassword(account, password)
}

// loginBrowser opens a real browser window so the user can log in there
// (QR/WeChat/phone/password) and adopts the resulting session. When no window
// can be shown (SSH/container/headless) it falls back to the in-terminal QR
// code. In API mode the cookie is imported into the API client; in browser mode
// the browser itself already holds the session, so it is just refreshed.
func (m *CommandManager) loginBrowser() (string, error) {
	if ok, err := m.b.IsLoggedIn(); err == nil && ok {
		m.RefreshLogin()
		return "已登录", nil
	}
	if m.browserLogin != nil {
		cookie, err := m.browserLogin(context.Background(), 3*time.Minute)
		if err == nil {
			if imp, ok := m.b.(backend.CookieImporter); ok {
				if err := imp.ImportCookie(cookie); err != nil {
					return "", err
				}
			}
			m.qrGen.Add(1) // stop any in-flight QR poller
			m.state.SetLoginQR("")
			m.RefreshLogin()
			return "已登录 ✓", nil
		}
		if !errors.Is(err, ErrNoDisplay) && !errors.Is(err, browser.ErrNotFound) {
			return "", err
		}
		// No window possible: fall back to the in-terminal QR so the user can
		// still log in (this is the SSH/container/headless case).
	}
	return m.loginQR()
}

// loginCookie adopts a cookie the user pasted from their browser.
func (m *CommandManager) loginCookie(cookie string) (string, error) {
	imp, ok := m.b.(backend.CookieImporter)
	if !ok {
		return "", fmt.Errorf("当前模式不需要导入 cookie")
	}
	if err := imp.ImportCookie(cookie); err != nil {
		return "", err
	}
	m.qrGen.Add(1) // stop any in-flight QR poller
	m.state.SetLoginQR("")
	m.RefreshLogin()
	return "已登录 ✓", nil
}

// CancelQRLogin stops any in-flight QR login and closes the popup. The TUI
// calls this on Esc, so the background poller cannot later resurrect the code
// or overwrite the cancellation message.
func (m *CommandManager) CancelQRLogin() {
	m.qrGen.Add(1)
	m.state.SetLoginQR("")
	m.state.SetMessage("已取消扫码登录")
}

// pollQRLogin polls the QR check endpoint in the background until the scan is
// confirmed, expires or fails, updating the shared status as it goes. gen is
// the generation this poller belongs to; when it no longer matches, another
// login/cancel superseded this one and the poller must stop quietly.
func (m *CommandManager) pollQRLogin(gen uint64) {
	misses := 0
	for {
		if m.qrGen.Load() != gen {
			return
		}
		// Primary signal: has the browser become logged in? This covers both
		// the terminal QR and the browser's own login page, which can use a
		// different unikey.
		if ok, err := m.b.IsLoggedIn(); err == nil && ok {
			m.finishLogin()
			return
		}

		status, err := m.b.PollQRLogin()
		if err != nil {
			// Tolerate a couple of transient failures (server restart, network
			// hiccup) instead of dropping the user's QR immediately.
			misses++
			if misses < 3 {
				time.Sleep(2 * time.Second)
				continue
			}
			m.state.SetLoginQR("")
			m.state.SetMessage("error: QR login: " + err.Error())
			return
		}
		misses = 0
		switch status {
		case "waiting":
			time.Sleep(2 * time.Second)
		case "scanned":
			m.state.SetMessage("已扫码，请在手机上确认...")
			time.Sleep(1 * time.Second)
		case "expired":
			m.state.SetLoginQR("")
			m.state.SetMessage("二维码已过期，请重新 /login")
			return
		case "success":
			m.finishLogin()
			return
		}
	}
}

// finishLogin clears the QR, refreshes login state and reports success.
func (m *CommandManager) finishLogin() {
	m.state.SetLoginQR("")
	m.RefreshLogin()
	m.state.SetMessage("已登录 ✓")
	// Refresh the browser in the background so it doesn't block the UI.
	go func() { _ = m.b.ReloadHome() }()
}

func (m *CommandManager) cmdSearch(args []string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("usage: /search <keyword>")
	}
	kw := strings.Join(args, " ")
	songs, err := m.b.Search(kw)
	if err != nil {
		return "", err
	}
	m.applySearchResults(songs)
	return formatSongs(songs), nil
}

// applySearchResults updates the queue/state after a (re)search or page change.
func (m *CommandManager) applySearchResults(songs []model.Song) {
	m.queue.SetSongs(songs)
	m.state.SetResults(songs)
	page, pages := m.b.SearchPageInfo()
	m.state.SetPage(page, pages)
	m.saveQueue()
}

// cmdMore loads the next page of the last search.
func (m *CommandManager) cmdMore() (string, error) {
	songs, err := m.b.SearchNext()
	if err != nil {
		return "", err
	}
	m.applySearchResults(songs)
	return formatSongs(songs), nil
}

// cmdPrevPage loads the previous page of the last search.
func (m *CommandManager) cmdPrevPage() (string, error) {
	songs, err := m.b.SearchPrev()
	if err != nil {
		return "", err
	}
	m.applySearchResults(songs)
	return formatSongs(songs), nil
}

func (m *CommandManager) cmdPlay(args []string) (string, error) {
	if len(args) == 0 {
		if err := m.b.Resume(); err != nil {
			return "", err
		}
		return "resumed", nil
	}
	idx, err := strconv.Atoi(args[0])
	if err != nil {
		return "", fmt.Errorf("usage: /play <n> (1-based index into last search)")
	}
	song, ok := m.queue.SongAt(idx)
	if !ok {
		return "", fmt.Errorf("no result at index %d (search first)", idx)
	}
	if err := m.b.Play(song); err != nil {
		return "", err
	}
	m.queue.SetCurrent(idx)
	m.saveQueue()
	st := m.state.Status()
	st.Song = &song
	st.Playing = true
	m.state.SetStatus(st)
	return fmt.Sprintf("playing: %s - %s", song.Name, song.Artists), nil
}

func (m *CommandManager) cmdMode(args []string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("usage: /mode <sequential|shuffle|loop|loopone>")
	}
	name := strings.ToLower(args[0])
	if !model.ValidMode(name) {
		return "", fmt.Errorf("unknown mode %q (want sequential|shuffle|loop|loopone)", name)
	}
	mode := model.Mode(name)
	if err := m.b.SetMode(mode); err != nil {
		return "", err
	}
	st := m.state.Status()
	st.Mode = mode
	m.state.SetStatus(st)
	return "mode: " + player.ModeName(mode), nil
}

func (m *CommandManager) cmdAdd(args []string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("usage: /add <n> (1-based index into last search)")
	}
	idx, err := strconv.Atoi(args[0])
	if err != nil {
		return "", fmt.Errorf("usage: /add <n>")
	}
	song, ok := m.queue.SongAt(idx)
	if !ok {
		return "", fmt.Errorf("no result at index %d (search first)", idx)
	}
	if err := m.b.AddToPlaylist(song); err != nil {
		return "", err
	}
	return fmt.Sprintf("added to playlist: %s - %s", song.Name, song.Artists), nil
}

func (m *CommandManager) cmdPlaylist() (string, error) {
	songs := m.queue.List()
	if len(songs) == 0 {
		return "queue is empty (use /search first)", nil
	}
	return "queue:\n" + formatSongs(songs), nil
}

func (m *CommandManager) cmdLyric() (string, error) {
	st := m.state.Status()
	if st.Song == nil || st.Song.ID == "" {
		return "", fmt.Errorf("no song playing (/play first)")
	}
	lines, err := m.b.Lyrics(*st.Song)
	if err != nil {
		return "", err
	}
	m.state.SetLyrics(lines)
	m.state.SetLyricVisible(true)
	return fmt.Sprintf("lyrics loaded (%d lines)", len(lines)), nil
}

func (m *CommandManager) cmdStatus() (string, error) {
	st := m.state.Status()
	if st.Song == nil {
		return "nothing playing", nil
	}
	playing := "paused"
	if st.Playing {
		playing = "playing"
	}
	return fmt.Sprintf("[%s] %s - %s  %s / %s  mode=%s",
		playing, st.Song.Name, st.Song.Artists,
		formatTime(st.Position), formatTime(st.Duration), player.ModeName(st.Mode)), nil
}

func formatSongs(songs []model.Song) string {
	if len(songs) == 0 {
		return "no results"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d results:\n", len(songs))
	for i, s := range songs {
		fmt.Fprintf(&b, "  %d. %s - %s", i+1, s.Name, s.Artists)
		if s.VIP {
			b.WriteString("  [VIP]")
		}
		if s.Album != "" {
			b.WriteString("  [" + s.Album + "]")
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func formatTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	m := int(sec) / 60
	s := int(sec) % 60
	return fmt.Sprintf("%02d:%02d", m, s)
}

const helpText = `netease commands:
  /login                      默认弹浏览器窗口扫码登录（无窗口时退回终端二维码）
  /login qr                   终端二维码登录（网易云 App 或微信扫码）
  /login password [账号 密码]  账号密码登录（不带参数会弹出输入框，密码不回显）
  /login browser              打开浏览器窗口登录（手机/密码/微信皆可），自动导入会话
  /login cookie MUSIC_U=...   粘贴浏览器里的 cookie 登录
  /search <keyword>           search songs
  /more | /prevpage           next / previous results page
  /play <n>                   play the n-th search result (1-based)
  /pause | /resume | /stop    playback control
  /next | /previous           previous/next track
  /mode <m>                   sequential | shuffle | loop | loopone
  /add <n>                    add the n-th result to "我喜欢的音乐"
  /playlist                   show the current queue
  /lyric                      show lyrics for the current song
  /status                     show player status
  /help                       show this help
  /quit                       exit`

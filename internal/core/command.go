package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"netease/internal/model"
	"netease/internal/player"
	"netease/internal/store"
	"netease/internal/web"
)

// ErrQuit signals that the user asked to exit the session.
var ErrQuit = errors.New("quit")

// CommandManager parses slash commands and executes them against the web
// controller, updating shared state as it goes.
type CommandManager struct {
	web   *web.Controller
	state *StateManager
	queue *player.Queue
	bus   *EventBus
	store *store.Store
}

// NewCommandManager wires a command manager to its collaborators.
func NewCommandManager(w *web.Controller, s *StateManager, q *player.Queue, bus *EventBus) *CommandManager {
	return &CommandManager{web: w, state: s, queue: q, bus: bus}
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
		err = m.web.Pause()
	case "/resume":
		err = m.web.Resume()
	case "/stop":
		err = m.web.Pause()
	case "/next":
		err = m.web.Next()
	case "/previous", "/prev":
		err = m.web.Previous()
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
		m.bus.Publish(model.Event{Type: model.EventError, Data: err.Error()})
		m.state.SetMessage("error: " + err.Error())
		return msg, err
	}
	if msg != "" {
		m.state.SetMessage(msg)
	}
	return msg, nil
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
	st, err := m.web.Status()
	if err != nil {
		return
	}
	if cur, ok := m.queue.Current(); ok && st.Song != nil && st.Song.ID == "" {
		st.Song.ID = cur.ID
	}
	// Preserve the login flag: RefreshLogin updates it separately, and Status()
	// doesn't carry it (so it would otherwise reset to false every poll).
	st.LoggedIn = m.state.Status().LoggedIn
	m.state.SetStatus(st)
}

// RefreshLogin updates the logged-in flag from the session cookie.
func (m *CommandManager) RefreshLogin() {
	ok, err := m.web.IsLoggedIn()
	if err != nil {
		return
	}
	st := m.state.Status()
	st.LoggedIn = ok
	m.state.SetStatus(st)
}

func (m *CommandManager) cmdLogin(args []string) (string, error) {
	if len(args) >= 2 {
		if err := m.web.LoginPassword(args[0], args[1]); err != nil {
			return "", err
		}
		return "login submitted; waiting for result...", nil
	}
	// Already logged in -> don't show a QR again.
	if ok, err := m.web.IsLoggedIn(); err == nil && ok {
		m.RefreshLogin()
		return "已登录", nil
	}
	qr, err := m.web.LoginQR()
	if err != nil {
		return "", err
	}
	m.state.SetLoginQR(qr)
	go m.pollQRLogin()
	// Navigate the browser away from its own login page so only the terminal
	// QR is shown (avoids two different QR codes).
	go func() { _ = m.web.ReloadHome() }()
	return "请用网易云音乐 App 扫描下方二维码登录", nil
}

// pollQRLogin polls the QR check endpoint in the background until the scan is
// confirmed, expires or fails, updating the shared status as it goes.
func (m *CommandManager) pollQRLogin() {
	for {
		// Primary signal: has the browser become logged in? This covers both
		// the terminal QR and the browser's own login page, which can use a
		// different unikey.
		if ok, err := m.web.IsLoggedIn(); err == nil && ok {
			m.finishLogin()
			return
		}

		status, err := m.web.PollQRLogin()
		if err != nil {
			m.state.SetLoginQR("")
			m.state.SetMessage("error: QR login: " + err.Error())
			return
		}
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
	go func() { _ = m.web.ReloadHome() }()
}

func (m *CommandManager) cmdSearch(args []string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("usage: /search <keyword>")
	}
	kw := strings.Join(args, " ")
	songs, err := m.web.Search(kw)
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
	page, pages := m.web.SearchPageInfo()
	m.state.SetPage(page, pages)
	m.saveQueue()
	m.bus.Publish(model.Event{Type: model.EventSearch, Data: songs})
}

// cmdMore loads the next page of the last search.
func (m *CommandManager) cmdMore() (string, error) {
	songs, err := m.web.SearchNext()
	if err != nil {
		return "", err
	}
	m.applySearchResults(songs)
	return formatSongs(songs), nil
}

// cmdPrevPage loads the previous page of the last search.
func (m *CommandManager) cmdPrevPage() (string, error) {
	songs, err := m.web.SearchPrev()
	if err != nil {
		return "", err
	}
	m.applySearchResults(songs)
	return formatSongs(songs), nil
}

func (m *CommandManager) cmdPlay(args []string) (string, error) {
	if len(args) == 0 {
		if err := m.web.Resume(); err != nil {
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
	if err := m.web.Play(song); err != nil {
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
	if err := m.web.SetMode(mode); err != nil {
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
	if err := m.web.AddToPlaylist(song); err != nil {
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
	lines, err := m.web.Lyrics(*st.Song)
	if err != nil {
		return "", err
	}
	m.state.SetLyrics(lines)
	m.state.SetLyricVisible(true)
	m.bus.Publish(model.Event{Type: model.EventLyric, Data: lines})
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
  /login [account password]   login via QR (default) or account+password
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

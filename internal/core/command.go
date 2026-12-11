package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"liltune/internal/model"
	"liltune/internal/ncm"
	"liltune/internal/player"
	"liltune/internal/store"
)

// ErrQuit signals that the user asked to exit the session.
var ErrQuit = errors.New("quit")

// CommandManager parses slash commands and executes them against the music
// controller, updating shared state as it goes.
type CommandManager struct {
	b     *ncm.Controller
	state *StateManager
	queue *player.Queue
	store *store.Store

	// qrGen tracks the active QR-login attempt, so a stale background poller can
	// stop quietly when a newer login/cancel supersedes it.
	qrGen  atomic.Uint64
	modeMu sync.Mutex
}

// NewCommandManager wires a command manager to its collaborators.
func NewCommandManager(b *ncm.Controller, s *StateManager, q *player.Queue) *CommandManager {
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
	case "/playlists":
		msg, err = m.cmdPlaylists()
	case "/open":
		msg, err = m.cmdOpen(args)
	case "/recent":
		msg, err = m.cmdRecent()
	case "/addto":
		msg, err = m.cmdAddToPlaylist(args)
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

// RefreshStatus reads the real playback state and updates shared state. Errors
// are ignored here so the poller never dies on a transient hiccup.
func (m *CommandManager) RefreshStatus() {
	st, err := m.b.Status()
	if err != nil {
		return
	}
	if cur, ok := m.queue.Current(); ok && st.Song != nil && st.Song.ID == "" {
		st.Song.ID = cur.ID
	}
	if load := m.state.setPlayback(st); load != nil {
		go m.loadLyrics(*st.Song, load)
	}
}

// RefreshLogin updates the logged-in flag from the session cookie.
func (m *CommandManager) RefreshLogin() {
	ok, err := m.b.IsLoggedIn()
	if err != nil {
		return
	}
	account := ""
	if ok {
		account = m.b.AccountName()
	}
	m.state.setLogin(ok, account)
}

func (m *CommandManager) cmdLogin(args []string) (string, error) {
	if len(args) == 0 {
		// Default: in-terminal QR code, scannable with the NetEase app or WeChat.
		return m.loginQR()
	}
	switch strings.ToLower(args[0]) {
	case "qr", "code", "scan", "二维码":
		return m.loginQR()
	case "password", "pwd", "账号", "密码":
		if len(args) < 3 {
			return "", fmt.Errorf("用法: /login password <账号> <密码>（在终端里直接输入 /login password 会弹出输入框，密码不会回显、也不会进 shell 历史）")
		}
		return m.loginPassword(args[1], args[2])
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
		return "", fmt.Errorf("未知的登录方式 %q（可选: /login [qr|password|cookie]）", args[0])
	}
}

// loginQR starts the QR login flow (NetEase app or WeChat scan).
func (m *CommandManager) loginQR() (string, error) {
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
	m.qrGen.Add(1)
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

// loginCookie adopts a cookie the user pasted from their browser.
func (m *CommandManager) loginCookie(cookie string) (string, error) {
	if err := m.b.ImportCookie(cookie); err != nil {
		return "", err
	}
	m.qrGen.Add(1)
	m.state.SetLoginQR("")
	m.RefreshLogin()
	return "已登录 ✓", nil
}

// CancelQRLogin stops any in-flight QR login and closes the popup.
func (m *CommandManager) CancelQRLogin() {
	m.qrGen.Add(1)
	m.state.SetLoginQR("")
	m.state.SetMessage("已取消扫码登录")
}

// pollQRLogin polls the QR check endpoint in the background until the scan is
// confirmed, expires or fails.
func (m *CommandManager) pollQRLogin(gen uint64) {
	misses := 0
	for {
		if m.qrGen.Load() != gen {
			return
		}
		if ok, err := m.b.IsLoggedIn(); err == nil && ok {
			m.finishLogin()
			return
		}
		status, err := m.b.PollQRLogin()
		if err != nil {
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
	m.RefreshStatus()
	return fmt.Sprintf("playing: %s - %s", song.Name, song.Artists), nil
}

func (m *CommandManager) cmdMode(args []string) (string, error) {
	m.modeMu.Lock()
	defer m.modeMu.Unlock()
	if len(args) == 0 {
		return "当前模式：" + player.ModeName(m.b.Mode()) + " · F2 切换", nil
	}
	name := strings.ToLower(args[0])
	mode := model.Mode(name)
	switch name {
	case "next":
		mode = player.NextMode(m.b.Mode())
	case "随机", "随机播放":
		mode = model.ModeShuffle
	case "顺序", "顺序播放":
		mode = model.ModeSequential
	case "单曲", "单曲循环":
		mode = model.ModeLoopOne
	case "循环", "列表循环":
		mode = model.ModeLoop
	}
	if !model.ValidMode(string(mode)) {
		return "", fmt.Errorf("可选模式：随机、顺序、列表循环、单曲循环")
	}
	if err := m.b.SetMode(mode); err != nil {
		return "", err
	}
	m.state.setMode(mode)
	if m.store != nil {
		_ = m.store.Set("playback_mode", string(mode))
	}
	return "播放模式：" + player.ModeName(mode), nil
}

func (m *CommandManager) cmdPlaylist() (string, error) {
	songs := m.queue.List()
	if len(songs) == 0 {
		return "queue is empty (use /search first)", nil
	}
	return "queue:\n" + formatSongs(songs), nil
}

// cmdPlaylists lists the user's playlists (歌单) and caches them for /open.
func (m *CommandManager) cmdPlaylists() (string, error) {
	pls, err := m.b.Playlists()
	if err != nil {
		return "", err
	}
	m.state.SetPlaylists(pls)
	return formatPlaylists(pls), nil
}

// cmdOpen loads the n-th playlist (from /playlists) into the queue.
func (m *CommandManager) cmdOpen(args []string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("usage: /open <n> (1-based index into /playlists)")
	}
	idx, err := strconv.Atoi(args[0])
	if err != nil {
		return "", fmt.Errorf("usage: /open <n>")
	}
	playlists := m.state.Playlists()
	if idx < 1 || idx > len(playlists) {
		return "", fmt.Errorf("no playlist at index %d (run /playlists first)", idx)
	}
	pl := playlists[idx-1]
	songs, err := m.b.PlaylistSongs(pl.ID)
	if err != nil {
		return "", err
	}
	if len(songs) == 0 {
		return "", fmt.Errorf("歌单「%s」为空", pl.Name)
	}
	m.applySearchResults(songs)
	return fmt.Sprintf("歌单「%s」加载了 %d 首，回车播放第 1 首", pl.Name, len(songs)), nil
}

// cmdRecent lists the user's recently played songs.
func (m *CommandManager) cmdRecent() (string, error) {
	songs, err := m.b.RecentSongs()
	if err != nil {
		return "", err
	}
	m.applySearchResults(songs)
	return formatSongs(songs), nil
}

// cmdAddToPlaylist adds a song to a specific playlist (歌单).
func (m *CommandManager) cmdAddToPlaylist(args []string) (string, error) {
	if len(args) < 2 {
		return "", fmt.Errorf("usage: /addto <songID> <playlistID>")
	}
	if err := m.b.AddSongToPlaylist(args[0], args[1]); err != nil {
		return "", err
	}
	return "已加入歌单 ✓", nil
}

func (m *CommandManager) loadLyrics(song model.Song, load *lyricLoad) {
	load.lines, load.err = m.b.Lyrics(song)
	close(load.done)
}

func (m *CommandManager) cmdLyric() (string, error) {
	s := m.state
	s.mu.Lock()
	song, load := s.status.Song, s.lyrics
	if song == nil || load == nil {
		s.mu.Unlock()
		return "", fmt.Errorf("no song playing (/play first)")
	}
	// Reuse the automatic request. Explicitly opening the page can retry a failure.
	select {
	case <-load.done:
		if load.err != nil {
			load = &lyricLoad{done: make(chan struct{})}
			s.lyrics = load
			go m.loadLyrics(*song, load)
		}
	default:
	}
	s.lyricVisible = true
	s.mu.Unlock()
	<-load.done
	if load.err != nil {
		return "", load.err
	}
	return fmt.Sprintf("lyrics loaded (%d lines)", len(load.lines)), nil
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

func formatPlaylists(pls []model.Playlist) string {
	if len(pls) == 0 {
		return "no playlists"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d 个歌单：\n", len(pls))
	for i, p := range pls {
		fmt.Fprintf(&b, "  %d. %s  [%d 首]\n", i+1, p.Name, p.TrackCount)
	}
	return strings.TrimRight(b.String(), "\n")
}

const helpText = `liltune commands:
  /login                      在终端显示登录二维码（登录态自动保存）
  /login password [账号 密码]  账号密码登录（不带参数会弹出输入框，密码不回显）
  /login cookie MUSIC_U=...   粘贴浏览器里的 cookie 登录
  /search <keyword>           search songs
  /more | /prevpage           next / previous results page
  /play <n>                   play the n-th search result (1-based)
  /pause | /resume | /stop    playback control
  /next | /previous           previous/next track
  /mode [模式]                 随机 | 顺序 | 列表循环 | 单曲循环（F2 切换）
  /addto <songID> <playlistID>  add a song to a playlist
  /playlists                  list your playlists (歌单)
  /open <n>                   load the n-th playlist (from /playlists)
  /recent                     list recently played songs
  /playlist                   show the current queue
  /lyric                      show lyrics for the current song
  /status                     show player status
  /help                       show this help
  /quit                       exit`

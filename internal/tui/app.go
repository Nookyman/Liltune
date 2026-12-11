// Package tui implements the terminal interface with Bubble Tea.
package tui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"liltune/internal/core"
	"liltune/internal/model"
)

// Page is a screen in the terminal UI.
type Page int

const (
	PageHome Page = iota
	PageSearch
	PagePlaylist
	PagePlaylistSongs
	PageLyric
	PageAddToPlaylist
)

// Model is the Bubble Tea root model.
type Model struct {
	engine *core.Engine
	input  textinput.Model
	width  int
	height int

	page        Page
	prevPage    Page // where /lyric came from, so Esc can return there
	cursor      int  // selected index into the current list
	homeCursor  int  // selected menu item on the home screen
	lyricScroll int  // manual lyric scroll offset (0 = follow playback)

	// pendingAddSong is the song the user wants to add to a playlist; addFrom is
	// the page to return to after the add-to-playlist flow.
	pendingAddSong *model.Song
	addFrom        Page

	qrVisible bool      // last rendered state of the QR login popup
	qrSince   time.Time // when the current QR was requested

	spinner    spinner.Model
	loading    bool
	loadingMsg string

	// Account/password login prompt (nil when closed).
	loginPrompt *loginPrompt
	userInput   textinput.Model
	passInput   textinput.Model
}

// loginPrompt holds the state of the masked credential prompt.
type loginPrompt struct {
	step    int // 0 = account, 1 = password
	account string
}

// New returns a Model bound to the engine.
func New(engine *core.Engine) *Model {
	ti := textinput.New()
	ti.Placeholder = "输入歌名搜索"
	ti.Prompt = "❯ "
	ti.Focus()

	sp := spinner.New()
	sp.Spinner = spinner.Dot

	user := textinput.New()
	user.Placeholder = "手机号 / 邮箱"
	user.Prompt = "❯ "

	pass := textinput.New()
	pass.Placeholder = "密码（不会回显）"
	pass.Prompt = "❯ "
	pass.EchoMode = textinput.EchoPassword
	pass.EchoCharacter = '•'

	return &Model{engine: engine, input: ti, spinner: sp, userInput: user, passInput: pass}
}

// Init starts the one-second status refresh ticker and the spinner.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		tea.Tick(200*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) }),
		m.spinner.Tick,
	)
}

type tickMsg time.Time

// commandDoneMsg is sent when an asynchronous command finishes.
type commandDoneMsg struct{}

// Update handles messages and forces a full repaint whenever the QR login popup
// appears or disappears.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	showing := m.engine.State.LoginQR() != ""
	if showing != m.qrVisible {
		m.qrVisible = showing
		if showing {
			m.qrSince = time.Now()
		} else {
			m.qrSince = time.Time{}
		}
		if cmd == nil {
			return next, tea.ClearScreen
		}
		return next, tea.Batch(cmd, tea.ClearScreen)
	}
	return next, cmd
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		return m, tea.Tick(200*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case commandDoneMsg:
		m.loading = false
		m.loadingMsg = ""
		return m, nil

	case tea.KeyMsg:
		// Ctrl+C always quits.
		if msg.Type == tea.KeyCtrlC {
			return m, tea.Quit
		}
		if m.loginPrompt != nil {
			return m.updateLoginPrompt(msg)
		}
		// QR 登录弹窗：Esc 取消，其他键忽略。
		if m.engine.State.LoginQR() != "" {
			if msg.Type == tea.KeyEsc {
				m.engine.Cmds.CancelQRLogin()
			}
			return m, nil
		}
		if msg.Type == tea.KeyF2 {
			return m, func() tea.Msg { _, _ = m.engine.Cmds.Execute("/mode next"); return nil }
		}
		return m.handleKey(msg)
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// handleKey routes a key press to the active page.
func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.page {
	case PageHome:
		return m.handleHomeKey(msg)
	case PageSearch:
		return m.handleSearchKey(msg)
	case PagePlaylist:
		return m.handlePlaylistKey(msg)
	case PagePlaylistSongs:
		return m.handlePlaylistSongsKey(msg)
	case PageLyric:
		return m.handleLyricKey(msg)
	case PageAddToPlaylist:
		return m.handleAddToPlaylistKey(msg)
	}
	return m, nil
}

// ---------------------------------------------------------------------------
// Home

func (m *Model) handleHomeKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.homeCursor > 0 {
			m.homeCursor--
		}
	case "down", "j":
		if m.homeCursor < 2 {
			m.homeCursor++
		}
	case "enter":
		switch m.homeCursor {
		case 0: // 登录
			return m, m.exec("/login")
		case 1: // 搜歌
			m.page = PageSearch
			m.input.Focus()
			m.cursor = 0
		case 2: // 歌单
			m.page = PagePlaylist
			m.cursor = 0
			return m, m.exec("/playlists")
		}
	}
	return m, nil
}

// ---------------------------------------------------------------------------
// Search

func (m *Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.page = PageHome
		return m, nil
	}

	switch msg.Type {
	case tea.KeyEnter:
		line := strings.TrimSpace(m.input.Value())
		m.input.Reset()
		if line == "" {
			// Empty input + results -> play the selected song.
			if cmd := m.playSelected(); cmd != nil {
				return m, cmd
			}
			return m, nil
		}
		if strings.HasPrefix(line, "/") {
			return m, m.exec(line)
		}
		return m, m.exec("/search " + line)

	case tea.KeyUp:
		if m.input.Value() == "" {
			m.moveCursor(-1)
			return m, nil
		}
	case tea.KeyDown:
		if m.input.Value() == "" {
			m.moveCursor(1)
			return m, nil
		}
	case tea.KeyLeft:
		if m.input.Value() == "" {
			return m, m.exec("/previous")
		}
	case tea.KeyRight:
		if m.input.Value() == "" {
			return m, m.exec("/next")
		}
	}

	// Shortcut keys only when the input line is empty.
	if m.input.Value() == "" {
		switch msg.String() {
		case " ":
			cmd := "/pause"
			if !m.engine.State.Status().Playing {
				cmd = "/resume"
			}
			return m, m.exec(cmd)
		case "tab":
			return m, m.openLyric()
		case "[":
			return m, m.exec("/prevpage")
		case "]":
			return m, m.exec("/more")
		}
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// ---------------------------------------------------------------------------
// Playlists

func (m *Model) handlePlaylistKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.page = PageHome
		return m, nil
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "enter":
		results := m.engine.State.Results()
		if m.cursor >= 0 && m.cursor < len(results) {
			return m, m.openPlaylist(m.cursor + 1)
		}
	case "tab":
		return m, m.openLyric()
	}
	return m, nil
}

func (m *Model) handlePlaylistSongsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.page = PagePlaylist
		return m, m.exec("/playlists")
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "enter":
		if cmd := m.playSelected(); cmd != nil {
			return m, cmd
		}
	case " ":
		cmd := "/pause"
		if !m.engine.State.Status().Playing {
			cmd = "/resume"
		}
		return m, m.exec(cmd)
	case "tab":
		return m, m.openLyric()
	}
	return m, nil
}

// ---------------------------------------------------------------------------
// Lyric

func (m *Model) handleLyricKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "tab":
		m.page = m.prevPage
		if m.page == PageLyric {
			m.page = PageHome
		}
		return m, nil
	case "up", "k":
		m.scrollLyrics(-1)
	case "down", "j":
		m.scrollLyrics(1)
	}
	return m, nil
}

// ---------------------------------------------------------------------------
// Add-to-playlist

func (m *Model) handleAddToPlaylistKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.pendingAddSong = nil
		m.page = m.addFrom
		return m, nil
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "enter":
		playlists := m.engine.State.Playlists()
		if m.cursor >= 0 && m.cursor < len(playlists) && m.pendingAddSong != nil {
			pl := playlists[m.cursor]
			songID := m.pendingAddSong.ID
			m.pendingAddSong = nil
			m.page = m.addFrom
			return m, m.exec(fmt.Sprintf("/addto %s %s", songID, pl.ID))
		}
	}
	return m, nil
}

// ---------------------------------------------------------------------------
// Navigation helpers

// openLyric enters the lyric page (from any page), remembering where to return.
func (m *Model) openLyric() tea.Cmd {
	st := m.engine.State.Status()
	if st.Song == nil || st.Song.ID == "" {
		return nil
	}
	m.prevPage = m.page
	m.page = PageLyric
	m.lyricScroll = 0
	return m.exec("/lyric")
}

// openPlaylist loads the n-th playlist (1-based) and shows its songs.
func (m *Model) openPlaylist(n int) tea.Cmd {
	m.page = PagePlaylistSongs
	m.cursor = 0
	return m.exec(fmt.Sprintf("/open %d", n))
}

func (m *Model) moveCursor(delta int) {
	results := m.engine.State.Results()
	if len(results) == 0 {
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(results) {
		m.cursor = len(results) - 1
	}
}

func (m *Model) scrollLyrics(delta int) {
	m.lyricScroll += delta
	if m.lyricScroll < 0 {
		m.lyricScroll = 0
	}
}

func (m *Model) playSelected() tea.Cmd {
	results := m.engine.State.Results()
	if len(results) == 0 {
		return nil
	}
	return m.exec(fmt.Sprintf("/play %d", m.cursor+1))
}

// exec runs a slash command asynchronously so the terminal stays responsive.
func (m *Model) exec(line string) tea.Cmd {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	// /a：把当前选中的歌加入歌单（进入选择歌单流程）。
	if parseACmd(line) {
		return m.startAddToPlaylist(m.cursor + 1)
	}
	// 翻页命令防抖：上一个命令还没完成时忽略新的翻页。
	if isPageCmd(line) && m.loading {
		return nil
	}
	if isSearchOrPageCmd(line) {
		m.cursor = 0
	}
	if isBarePasswordLogin(line) {
		m.openLoginPrompt()
		return nil
	}
	m.loading = true
	m.loadingMsg = loadingLabel(line)
	return func() tea.Msg {
		_, err := m.engine.Cmds.Execute(line)
		if errors.Is(err, core.ErrQuit) {
			return tea.Quit
		}
		return commandDoneMsg{}
	}
}

// startAddToPlaylist records the song at idx (1-based) and opens the playlist
// picker.
func (m *Model) startAddToPlaylist(idx int) tea.Cmd {
	results := m.engine.State.Results()
	if idx < 1 || idx > len(results) {
		return nil
	}
	song := results[idx-1]
	m.pendingAddSong = &song
	m.addFrom = m.page
	m.page = PageAddToPlaylist
	m.cursor = 0
	m.loading = true
	m.loadingMsg = "加载歌单"
	return func() tea.Msg {
		_, _ = m.engine.Cmds.Execute("/playlists")
		return commandDoneMsg{}
	}
}

// parseACmd reports whether the line is the bare "/a" add-to-playlist command.
func parseACmd(line string) bool {
	fields := strings.Fields(strings.TrimSpace(line))
	return len(fields) == 1 && strings.EqualFold(fields[0], "/a")
}

// isBarePasswordLogin reports whether the user asked for the interactive
// account/password prompt (no credentials on the command line).
func isBarePasswordLogin(line string) bool {
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "/login password", "/login pwd":
		return true
	}
	return false
}

func (m *Model) openLoginPrompt() {
	m.loginPrompt = &loginPrompt{step: 0}
	m.userInput.SetValue("")
	m.passInput.SetValue("")
	m.userInput.Focus()
	m.passInput.Blur()
}

// updateLoginPrompt drives the two-step credential prompt.
func (m *Model) updateLoginPrompt(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.loginPrompt = nil
		m.userInput.Blur()
		m.passInput.Blur()
		m.engine.State.SetMessage("已取消登录")
		return m, nil
	case tea.KeyEnter:
		if m.loginPrompt.step == 0 {
			account := strings.TrimSpace(m.userInput.Value())
			if account == "" {
				return m, nil
			}
			m.loginPrompt.account = account
			m.loginPrompt.step = 1
			m.userInput.Blur()
			m.passInput.Focus()
			return m, nil
		}
		account, password := m.loginPrompt.account, m.passInput.Value()
		m.loginPrompt = nil
		m.userInput.Blur()
		m.passInput.Blur()
		if password == "" {
			m.engine.State.SetMessage("error: 密码不能为空")
			return m, nil
		}
		m.loading = true
		m.loadingMsg = "登录中"
		return m, func() tea.Msg {
			msg, err := m.engine.Cmds.LoginPassword(account, password)
			if err != nil {
				m.engine.State.SetMessage("error: " + err.Error())
			} else if msg != "" {
				m.engine.State.SetMessage(msg)
			}
			return commandDoneMsg{}
		}
	}

	var cmd tea.Cmd
	if m.loginPrompt.step == 0 {
		m.userInput, cmd = m.userInput.Update(msg)
	} else {
		m.passInput, cmd = m.passInput.Update(msg)
	}
	return m, cmd
}

func isSearchOrPageCmd(line string) bool {
	l := strings.ToLower(line)
	for _, p := range []string{"/search", "/more", "/nextpage", "/next-page", "/prevpage", "/prev-page"} {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

// isPageCmd reports whether the command is a page flip (next/previous page).
func isPageCmd(line string) bool {
	l := strings.ToLower(line)
	for _, p := range []string{"/more", "/nextpage", "/next-page", "/prevpage", "/prev-page"} {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

func loadingLabel(line string) string {
	switch {
	case strings.HasPrefix(line, "/search"):
		return "搜索中"
	case strings.HasPrefix(line, "/play"):
		return "切歌中"
	case strings.HasPrefix(line, "/next"), strings.HasPrefix(line, "/previous"), strings.HasPrefix(line, "/prev"):
		return "切歌中"
	case strings.HasPrefix(line, "/login"):
		return "登录中"
	case strings.HasPrefix(line, "/playlists"):
		return "加载歌单"
	case strings.HasPrefix(line, "/open"):
		return "打开歌单"
	case strings.HasPrefix(line, "/recent"):
		return "加载最近播放"
	default:
		return "加载中"
	}
}

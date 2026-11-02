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

	"netease/internal/core"
)

// Model is the Bubble Tea root model.
type Model struct {
	engine *core.Engine
	input  textinput.Model
	width  int
	height int
	cursor int // selected index into the last search results

	lyricScroll int // manual lyric scroll offset (0 = follow playback)

	spinner    spinner.Model
	loading    bool
	loadingMsg string
}

// New returns a Model bound to the engine.
func New(engine *core.Engine) *Model {
	ti := textinput.New()
	ti.Placeholder = "搜索歌曲：直接输入歌名 · / 开头为命令"
	ti.Prompt = "❯ "
	ti.Focus()

	sp := spinner.New()
	sp.Spinner = spinner.Dot

	return &Model{engine: engine, input: ti, spinner: sp}
}

// Init starts the one-second status refresh ticker and the spinner.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) }),
		m.spinner.Tick,
	)
}

type tickMsg time.Time

// commandDoneMsg is sent when an asynchronous command finishes.
type commandDoneMsg struct{}

// Update handles key events, the ticker and window resizes.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		return m, tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case commandDoneMsg:
		m.loading = false
		m.loadingMsg = ""
		return m, nil

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			return m, tea.Quit

		case tea.KeyEnter:
			line := strings.TrimSpace(m.input.Value())
			m.input.Reset()
			if line == "" {
				// Empty input + results shown -> play the selected song.
				if cmd := m.playSelected(); cmd != nil {
					return m, cmd
				}
				return m, nil
			}
			if strings.HasPrefix(line, "/") {
				return m, m.exec(line)
			}
			// Default: bare input is a search.
			return m, m.exec("/search " + line)

		case tea.KeyUp:
			if m.input.Value() == "" {
				if m.engine.State.LyricVisible() {
					m.scrollLyrics(-1)
				} else {
					m.moveCursor(-1)
				}
				return m, nil
			}
		case tea.KeyDown:
			if m.input.Value() == "" {
				if m.engine.State.LyricVisible() {
					m.scrollLyrics(1)
				} else {
					m.moveCursor(1)
				}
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

		default:
			// Shortcut keys only apply when the input line is empty; otherwise
			// they are ordinary typing.
			if m.input.Value() == "" {
				switch msg.String() {
				case " ":
					cmd := "/pause"
					if !m.engine.State.Status().Playing {
						cmd = "/resume"
					}
					return m, m.exec(cmd)
				case "l":
					m.toggleLyric()
					return m, nil
				case "[":
					return m, m.exec("/prevpage")
				case "]":
					return m, m.exec("/more")
				}
			}
		}
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// moveCursor moves the selection by delta, clamped to the results bounds.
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

// scrollLyrics shifts the manual lyric scroll offset (used while the lyrics
// view is visible), so ↑/↓ browse lyrics without touching the song selection.
func (m *Model) scrollLyrics(delta int) {
	m.lyricScroll += delta
	if m.lyricScroll < 0 {
		m.lyricScroll = 0
	}
}

// playSelected plays the song under the cursor. Returns a cmd, or nil if no
// results are shown.
func (m *Model) playSelected() tea.Cmd {
	results := m.engine.State.Results()
	if len(results) == 0 {
		return nil
	}
	return m.exec(fmt.Sprintf("/play %d", m.cursor+1))
}

// exec runs a slash command asynchronously so the terminal stays responsive
// (and can show a spinner) while the browser works.
func (m *Model) exec(line string) tea.Cmd {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	if isSearchOrPageCmd(line) {
		m.cursor = 0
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

func isSearchOrPageCmd(line string) bool {
	l := strings.ToLower(line)
	for _, p := range []string{"/search", "/more", "/nextpage", "/next-page", "/prevpage", "/prev-page"} {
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
	default:
		return "加载中"
	}
}

func (m *Model) toggleLyric() {
	m.lyricScroll = 0
	if m.engine.State.LyricVisible() {
		m.engine.State.SetLyricVisible(false)
	} else {
		m.engine.Cmds.Execute("/lyric")
	}
}

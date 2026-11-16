package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"netease/internal/model"
	"netease/internal/player"
)

// Palette — NetEase's red/white/black theme: a single red accent, white text
// (terminal default), black background, and gray for dim/inactive text.
const (
	colRed  = "#ec4141"
	colBlue = "#7dd3fc"
	colDim  = "#8a8a8a"
)

// chromeRows is how many terminal rows the fixed parts of the main screen
// consume (header block, status line, input box, key-hint bar and the blank
// lines around them). The content area gets height-chromeRows rows so the
// input box stays visible even when a long result list would otherwise push it
// off the bottom of the terminal.
const chromeRows = 14

var (
	accentStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color(colRed)).Bold(true)
	dimStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color(colDim))
	hintStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color(colDim))
	errStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color(colRed)).Bold(true)
	curLineStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colRed))
	songStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colRed))
	playStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color(colRed)).Bold(true)
	pauseStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color(colDim))
	modeStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color(colRed))
	sepStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color(colDim))
	okStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color(colBlue))
	warnStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color(colDim))
	vipStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color(colRed))
	// Input box: only a top and bottom line (no left/right borders).
	searchBox = lipgloss.NewStyle().
			Border(lipgloss.Border{Top: "─", Bottom: "─"}).
			BorderForeground(lipgloss.Color(colRed)).
			Padding(0, 1)
)

// View renders the whole screen. While a QR login is pending it shows only the
// login popup, sized to the terminal so the code is never cut off.
func (m *Model) View() string {
	if m.loginPrompt != nil {
		return m.renderLoginPrompt()
	}
	if url := m.engine.State.LoginQR(); url != "" {
		return m.renderLoginModal(url)
	}
	w, h := m.screenSize()
	return fitScreen(m.renderMain(h), w, h-1)
}

// renderMain renders the normal player screen (header, status, content, input).
func (m *Model) renderMain(height int) string {
	st := m.engine.State.Status()

	var b strings.Builder
	b.WriteString(renderHeader(st))
	b.WriteString("\n\n")

	b.WriteString(renderStatus(st))
	b.WriteString("\n\n")

	// The input box and the key-hint bar at the bottom are fixed chrome and
	// must stay visible no matter how many results are shown; a long result
	// list used to push them off the bottom of the terminal. Give the content
	// area only the rows that are left after reserving that chrome.
	contentRows := height - chromeRows
	if contentRows < 3 {
		contentRows = 3
	}

	if m.loading {
		// While a command runs, show the live progress message when the backend
		// publishes one (e.g. "浏览器已打开…已等待 12s"), so long operations do
		// not look like the app is frozen.
		label := m.loadingMsg + "..."
		if msg := strings.TrimSpace(m.engine.State.Message()); msg != "" && !isError(msg) {
			label = msg
		}
		b.WriteString(m.spinner.View() + " " + label + "\n")
	} else {
		results := m.engine.State.Results()
		msg := m.engine.State.Message()
		switch {
		case m.engine.State.LyricVisible():
			if isError(msg) {
				b.WriteString(errStyle.Render(msg) + "\n")
			}
			b.WriteString(renderLyrics(m.engine.State.Lyrics(), st.Position, contentRows, m.lyricScroll))
		case len(results) > 0:
			if isError(msg) {
				b.WriteString(errStyle.Render(msg) + "\n")
			}
			page, pages := m.engine.State.Page()
			b.WriteString(renderResults(results, m.cursor, contentRows, page, pages))
		case msg != "":
			if isError(msg) {
				b.WriteString(errStyle.Render(msg))
			} else {
				b.WriteString(msg)
			}
		default:
			if st.LoggedIn {
				b.WriteString(dimStyle.Render("直接输入歌名搜索，回车播放 · /help 查看全部命令"))
			} else {
				b.WriteString(dimStyle.Render("先 /login 登录（弹浏览器扫码 / 微信 / 账号密码），再输入歌名搜索"))
			}
		}
	}

	b.WriteString("\n\n")
	b.WriteString(m.renderSearchBox())
	b.WriteString("\n")
	b.WriteString(hintStyle.Render("space=播放/暂停  ←/→=上一首/下一首  l=歌词  ↑/↓=选择  [ ]=翻页  /help=帮助  ctrl+c=退出"))

	return b.String()
}

// renderHeader draws a simple single-color title plus the login state.
func renderHeader(st model.Status) string {
	return accentStyle.Render("♪ netease") + "  " + loginStatus(st)
}

// loginStatus renders the login indicator: a filled dot plus the account name
// when signed in, so it is obvious at a glance that the session stuck.
func loginStatus(st model.Status) string {
	if st.LoggedIn {
		if st.Account != "" {
			return okStyle.Render("● 已登录 · " + st.Account)
		}
		return okStyle.Render("● 已登录")
	}
	return warnStyle.Render("○ 未登录 — 输入 /login 弹浏览器扫码")
}

// renderSearchBox renders the input as a full-width rounded box (like a chat
// input). The text input is resized to fill the line.
func (m *Model) renderSearchBox() string {
	inner := m.width - 4
	if inner < 16 {
		inner = 16
	}
	m.input.Width = inner - 2 // leave room for the "♪ " prompt
	return searchBox.Width(inner).Render(m.input.View())
}

// renderResults renders the search results as a scrollable window around the
// cursor, with the selected line highlighted.
func renderResults(results []model.Song, cursor, maxHeight, page, pages int) string {
	if len(results) == 0 {
		return dimStyle.Render("(无搜索结果)")
	}
	if maxHeight < 4 {
		maxHeight = 4
	}
	if maxHeight > 15 {
		maxHeight = 15
	}
	start := cursor - maxHeight/2
	if start < 0 {
		start = 0
	}
	end := start + maxHeight
	if end > len(results) {
		end = len(results)
		start = end - maxHeight
		if start < 0 {
			start = 0
		}
	}

	var b strings.Builder
	header := fmt.Sprintf("第 %d/%d 页 · %d 首 · ↑/↓ 选择，Enter 播放 · [ ] 翻页", page, pages, len(results))
	fmt.Fprintf(&b, "%s\n", dimStyle.Render(header))
	if start > 0 {
		fmt.Fprintf(&b, "%s\n", dimStyle.Render(fmt.Sprintf("  ↑ 还有 %d 首", start)))
	}
	for i := start; i < end; i++ {
		s := results[i]
		line := fmt.Sprintf("%2d. %s - %s", i+1, s.Name, s.Artists)
		if s.VIP {
			line += "  " + vipStyle.Render("[VIP]")
		}
		if i == cursor {
			b.WriteString(curLineStyle.Render("▶ " + line))
		} else {
			b.WriteString("  " + line)
		}
		b.WriteString("\n")
	}
	if end < len(results) {
		b.WriteString(dimStyle.Render(fmt.Sprintf("  ↓ 还有 %d 首", len(results)-end)))
	}
	return b.String()
}

// isError reports whether a command message is an error line (set by the
// command layer as "error: ...").
func isError(msg string) bool {
	return strings.HasPrefix(msg, "error:")
}

func renderStatus(st model.Status) string {
	if st.Song == nil {
		return dimStyle.Render("未在播放 — 直接输入歌名搜索，回车播放")
	}
	state := pauseStyle.Render("⏸ 已暂停")
	if st.Playing {
		state = playStyle.Render("▶ 播放中")
	}
	sep := sepStyle.Render("│")
	song := songStyle.Render(st.Song.Name + " - " + st.Song.Artists)
	bar := progressBar(st.Position, st.Duration, 24)
	if bar == "" {
		bar = dimStyle.Render("--:--/--:--")
	} else {
		bar = lipgloss.NewStyle().Foreground(lipgloss.Color(colRed)).Render(bar)
	}
	timeStr := dimStyle.Render(formatDur(st.Position) + "/" + formatDur(st.Duration))
	mode := modeStyle.Render(player.ModeName(st.Mode))
	return fmt.Sprintf("%s %s %s %s %s %s %s %s",
		state, sep, song, sep, bar, timeStr, sep, mode)
}

func progressBar(pos, dur float64, width int) string {
	if dur <= 0 || width <= 0 {
		return ""
	}
	filled := int(pos / dur * float64(width))
	if filled < 0 {
		filled = 0
	}
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func formatDur(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%02d:%02d", int(sec)/60, int(sec)%60)
}

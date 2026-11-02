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

// View renders the whole screen.
func (m *Model) View() string {
	st := m.engine.State.Status()

	var b strings.Builder
	b.WriteString(renderHeader(st))
	b.WriteString("\n\n")

	b.WriteString(renderStatus(st))
	b.WriteString("\n\n")

	if qr := m.engine.State.LoginQR(); qr != "" {
		b.WriteString(dimStyle.Render("请用网易云音乐 App 扫描二维码登录："))
		b.WriteString("\n")
		b.WriteString(qr)
		b.WriteString("\n")
	} else if m.loading {
		b.WriteString(m.spinner.View() + " " + m.loadingMsg + "...\n")
	} else {
		results := m.engine.State.Results()
		msg := m.engine.State.Message()
		switch {
		case m.engine.State.LyricVisible():
			if isError(msg) {
				b.WriteString(errStyle.Render(msg) + "\n")
			}
			b.WriteString(renderLyrics(m.engine.State.Lyrics(), st.Position, m.height-10, m.lyricScroll))
		case len(results) > 0:
			if isError(msg) {
				b.WriteString(errStyle.Render(msg) + "\n")
			}
			page, pages := m.engine.State.Page()
			b.WriteString(renderResults(results, m.cursor, m.height-10, page, pages))
		case msg != "":
			if isError(msg) {
				b.WriteString(errStyle.Render(msg))
			} else {
				b.WriteString(msg)
			}
		default:
			b.WriteString(dimStyle.Render("直接输入歌名搜索，回车播放 · /help 查看全部命令"))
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

// loginStatus renders the current login state: "已登录" or "请先登录".
func loginStatus(st model.Status) string {
	if st.LoggedIn {
		return okStyle.Render("● 已登录")
	}
	return warnStyle.Render("○ 请先登录")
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

package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"liltune/internal/model"
	"liltune/internal/player"
)

const (
	colRed  = "#ec4141"
	colBlue = "#7dd3fc"
	colDim  = "#8a8a8a"
)

// chromeRows is how many terminal rows the fixed parts of a list page consume
// (header, status, input box, key-hint bar). The content area gets the rest.
const chromeRows = 12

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

// View renders the whole screen for the active page.
func (m *Model) View() string {
	if m.loginPrompt != nil {
		return m.renderLoginPrompt()
	}
	if url := m.engine.State.LoginQR(); url != "" {
		return m.renderLoginModal(url)
	}
	w, h := m.screenSize()
	switch m.page {
	case PageHome:
		return fitScreen(m.renderHome(w), w, h-1)
	case PageSearch:
		return fitScreen(m.renderSearchPage(h), w, h-1)
	case PagePlaylist:
		return fitScreen(m.renderPlaylistPage(h), w, h-1)
	case PagePlaylistSongs:
		return fitScreen(m.renderPlaylistSongsPage(h), w, h-1)
	case PageLyric:
		return fitScreen(m.renderLyricPage(h), w, h-1)
	case PageAddToPlaylist:
		return fitScreen(m.renderAddToPlaylistPage(h), w, h-1)
	}
	return ""
}

// ---------------------------------------------------------------------------
// Home

func (m *Model) renderHome(w int) string {
	var b strings.Builder
	b.WriteString("\n") // 顶部留一行，不让 logo 顶在窗口最上面
	nlines := strings.Split(liltuneArt, "\n")
	maxW := 0
	for _, l := range nlines {
		if lw := ansi.StringWidth(l); lw > maxW {
			maxW = lw
		}
	}
	for _, line := range nlines {
		line = line + strings.Repeat(" ", maxW-ansi.StringWidth(line))
		b.WriteString(center(accentStyle.Render(line), w))
		b.WriteString("\n")
	}
	b.WriteString("\n\n")

	items := []string{"登录", "搜歌", "歌单"}
	for i, item := range items {
		if i == m.homeCursor {
			b.WriteString(center(curLineStyle.Render("▶ "+item), w))
		} else {
			b.WriteString(center("  "+item, w))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(center(renderMode(m.engine.State.Status()), w) + "\n")
	b.WriteString(center(hintStyle.Render("↑/↓ 选择 · Enter 确认 · Ctrl+C 退出"), w))
	return b.String()
}

// ---------------------------------------------------------------------------
// Search

func (m *Model) renderSearchPage(h int) string {
	st, lines, loading := m.engine.State.Playback()

	var b strings.Builder
	b.WriteString(renderHeader(st))
	b.WriteString("\n")
	b.WriteString(renderNowPlaying(st, lines, loading))
	b.WriteString("\n\n")

	contentRows := h - chromeRows
	if contentRows < 3 {
		contentRows = 3
	}

	if m.loading {
		b.WriteString(m.spinner.View() + " " + m.loadingMsg + "...\n")
	} else {
		results := m.engine.State.Results()
		msg := m.engine.State.Message()
		switch {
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
			b.WriteString(dimStyle.Render("输入歌名搜索，回车播放"))
		}
	}

	b.WriteString("\n\n")
	b.WriteString(m.renderSearchBox())
	b.WriteString("\n")
	b.WriteString(hintStyle.Render("↑/↓ 选择 · Enter 播放 · /a 加入歌单 · [ ] 翻页 · Tab 歌词 · Esc 返回"))
	return b.String()
}

// ---------------------------------------------------------------------------
// Playlists

func (m *Model) renderPlaylistPage(h int) string {
	var b strings.Builder
	b.WriteString(accentStyle.Render("♪ 歌单") + "  " + renderMode(m.engine.State.Status()))
	b.WriteString("\n\n")

	if m.loading {
		b.WriteString(m.spinner.View() + " " + m.loadingMsg + "...\n")
	} else {
		pls := m.engine.State.Playlists()
		if len(pls) > 0 {
			b.WriteString(renderPlaylistItems(pls, m.cursor, h-6))
		} else {
			b.WriteString(dimStyle.Render("（暂无歌单，或尚未登录）"))
		}
	}

	b.WriteString("\n\n")
	b.WriteString(hintStyle.Render("↑/↓ 选择 · Enter 打开歌单 · Tab 歌词 · Esc 返回首页"))
	return b.String()
}

// renderAddToPlaylistPage shows the playlist picker after pressing "a" on a song.
func (m *Model) renderAddToPlaylistPage(h int) string {
	var b strings.Builder
	if m.pendingAddSong != nil {
		b.WriteString(accentStyle.Render("♪ 加入歌单：") + songStyle.Render(m.pendingAddSong.Name))
	} else {
		b.WriteString(accentStyle.Render("♪ 选择歌单"))
	}
	b.WriteString("\n\n")

	if m.loading {
		b.WriteString(m.spinner.View() + " " + m.loadingMsg + "...\n")
	} else {
		pls := m.engine.State.Playlists()
		if len(pls) > 0 {
			b.WriteString(renderPlaylistItems(pls, m.cursor, h-6))
		} else {
			b.WriteString(dimStyle.Render("（暂无歌单，或尚未登录）"))
		}
	}

	b.WriteString("\n\n")
	b.WriteString(hintStyle.Render("↑/↓ 选择歌单 · Enter 确认加入 · Esc 返回"))
	return b.String()
}

func (m *Model) renderPlaylistSongsPage(h int) string {
	st, lines, loading := m.engine.State.Playback()

	var b strings.Builder
	b.WriteString(renderHeader(st))
	b.WriteString("\n")
	b.WriteString(renderNowPlaying(st, lines, loading))
	b.WriteString("\n\n")

	contentRows := h - chromeRows
	if contentRows < 3 {
		contentRows = 3
	}

	if m.loading {
		b.WriteString(m.spinner.View() + " " + m.loadingMsg + "...\n")
	} else {
		results := m.engine.State.Results()
		if len(results) > 0 {
			b.WriteString(renderResults(results, m.cursor, contentRows, 1, 1))
		} else {
			b.WriteString(dimStyle.Render("（歌单为空）"))
		}
	}

	b.WriteString("\n\n")
	b.WriteString(hintStyle.Render("↑/↓ 选择 · Enter 播放 · 空格 暂停 · Tab 歌词 · Esc 返回歌单"))
	return b.String()
}

// ---------------------------------------------------------------------------
// Lyric

func (m *Model) renderLyricPage(h int) string {
	st, lines, loading := m.engine.State.Playback()

	var b strings.Builder
	b.WriteString(accentStyle.Render("♪ 歌词") + "  " + renderMode(st))
	b.WriteString("  ")
	b.WriteString(songStyle.Render(func() string {
		if st.Song != nil {
			return st.Song.Name + " - " + st.Song.Artists
		}
		return ""
	}()))
	b.WriteString("\n")
	b.WriteString(renderStatus(st))
	b.WriteString("\n\n")
	if loading {
		b.WriteString(dimStyle.Render("正在加载歌词…"))
	} else {
		b.WriteString(renderLyrics(lines, st.Position, h-6, m.lyricScroll))
	}
	b.WriteString("\n\n")
	b.WriteString(hintStyle.Render("↑/↓ 滚动 · Esc/Tab 返回"))
	return b.String()
}

// ---------------------------------------------------------------------------
// Shared render helpers

func renderMode(st model.Status) string {
	return modeStyle.Render("F2 · " + player.ModeName(st.Mode))
}

func renderHeader(st model.Status) string {
	return accentStyle.Render("♪ liltune") + "  " + renderMode(st) + "  " + loginStatus(st)
}

func loginStatus(st model.Status) string {
	if st.LoggedIn {
		if st.Account != "" {
			return okStyle.Render("● 已登录 · " + st.Account)
		}
		return okStyle.Render("● 已登录")
	}
	return warnStyle.Render("○ 未登录")
}

func (m *Model) renderSearchBox() string {
	inner := m.width - 4
	if inner < 16 {
		inner = 16
	}
	m.input.Width = inner - 2
	return searchBox.Width(inner).Render(m.input.View())
}

// renderResults renders a list of songs as a scrollable window around the
// cursor, with the selected line highlighted.
func renderResults(results []model.Song, cursor, maxHeight, page, pages int) string {
	if len(results) == 0 {
		return dimStyle.Render("(无结果)")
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
	header := fmt.Sprintf("%d 首 · ↑/↓ 选择，Enter 播放", len(results))
	if pages > 1 {
		header = fmt.Sprintf("第 %d/%d 页 · %d 首 · ↑/↓ 选择，Enter 播放 · [ ] 翻页", page, pages, len(results))
	}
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

// renderPlaylistItems renders a list of playlists with the cursor highlight.
func renderPlaylistItems(pls []model.Playlist, cursor, maxHeight int) string {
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
	if end > len(pls) {
		end = len(pls)
		start = end - maxHeight
		if start < 0 {
			start = 0
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", dimStyle.Render(fmt.Sprintf("%d 个歌单 · ↑/↓ 选择，Enter 打开", len(pls))))
	for i := start; i < end; i++ {
		p := pls[i]
		line := fmt.Sprintf("%2d. %s  [%d 首]", i+1, p.Name, p.TrackCount)
		if i == cursor {
			b.WriteString(curLineStyle.Render("▶ " + line))
		} else {
			b.WriteString("  " + line)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// Keep one row below the title, including while paused or during an intro.
func renderNowPlaying(st model.Status, lines []model.LyricLine, loading bool) string {
	status := renderStatus(st)
	if st.Song == nil {
		return status
	}
	line := dimStyle.Render("♪")
	switch {
	case loading:
		line = dimStyle.Render("♪ 正在加载歌词…")
	case len(lines) == 0:
		line = dimStyle.Render("♪ 暂无歌词")
	default:
		idx := currentLyricIndex(lines, st.Position)
		if idx < 0 && lines[0].Untimed {
			idx = 0
		}
		if idx >= 0 && lines[idx].Text != "" {
			line = curLineStyle.Render("♪ " + lines[idx].Text)
		}
	}
	return status + "\n    " + line
}

// center pads s so it is horizontally centered in w columns.
func center(s string, w int) string {
	sw := ansi.StringWidth(s)
	if sw >= w {
		return s
	}
	return strings.Repeat(" ", (w-sw)/2) + s
}

// isError reports whether a command message is an error line.
func isError(msg string) bool {
	return strings.HasPrefix(msg, "error:")
}

func renderStatus(st model.Status) string {
	if st.Song == nil {
		return dimStyle.Render("未在播放")
	}
	if st.PlaybackError != "" {
		return songStyle.Render(st.Song.Name) + "  " + errStyle.Render(st.PlaybackError)
	}
	state := pauseStyle.Render("⏸")
	if st.Playing {
		state = playStyle.Render("▶")
	}
	sep := sepStyle.Render("│")
	song := songStyle.Render(st.Song.Name + " - " + st.Song.Artists)
	bar := progressBar(st.Position, st.Duration, 20)
	if bar == "" {
		bar = dimStyle.Render("--:--/--:--")
	}
	timeStr := dimStyle.Render(formatDur(st.Position) + "/" + formatDur(st.Duration))
	return fmt.Sprintf("%s %s %s %s %s %s", state, sep, song, sep, bar, timeStr)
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
	return playStyle.Render(strings.Repeat("━", filled)) + sepStyle.Render(strings.Repeat("─", width-filled))
}

func formatDur(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%02d:%02d", int(sec)/60, int(sec)%60)
}

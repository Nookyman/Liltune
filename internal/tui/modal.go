package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var modalStyle = lipgloss.NewStyle().
	Border(lipgloss.RoundedBorder()).
	BorderForeground(lipgloss.Color(colRed)).
	Padding(0, 1)

// renderLoginPrompt draws the two-step account/password dialog. The password
// field masks input, so nothing sensitive is echoed to the terminal.
func (m *Model) renderLoginPrompt() string {
	w, h := m.screenSize()
	boxW := w - 6
	if boxW > 46 {
		boxW = 46
	}
	if boxW < 16 {
		boxW = w - 4
	}

	var b strings.Builder
	b.WriteString(accentStyle.Render("账号登录"))
	b.WriteString("\n")

	if m.loginPrompt.step == 0 {
		b.WriteString(dimStyle.Render("账号（手机号 / 邮箱）"))
		b.WriteString("\n")
		b.WriteString(m.userInput.View())
		b.WriteString("\n\n")
		b.WriteString(dimStyle.Render("密码"))
		b.WriteString("\n")
		b.WriteString(dimStyle.Render("（下一步输入，不回显）"))
	} else {
		b.WriteString(dimStyle.Render("账号：" + m.loginPrompt.account))
		b.WriteString("\n\n")
		b.WriteString(dimStyle.Render("密码（不回显）"))
		b.WriteString("\n")
		b.WriteString(m.passInput.View())
	}
	b.WriteString("\n\n")
	b.WriteString(hintStyle.Render("Enter 确认 · Esc 取消"))

	box := modalStyle.Width(boxW).Render(b.String())
	return lipgloss.Place(w, h-1, lipgloss.Center, lipgloss.Center, box)
}

// fitScreen trims every line to width columns and drops lines past height so
// the renderer's bookkeeping always matches what the terminal displays.
func fitScreen(s string, width, height int) string {
	if width <= 0 && height <= 0 {
		return s
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if height > 0 && len(lines) > height {
		lines = lines[:height]
	}
	if width > 0 {
		for i, line := range lines {
			if ansi.StringWidth(line) > width {
				lines[i] = ansi.Truncate(line, width, "")
			}
		}
	}
	return strings.Join(lines, "\n")
}

// screenSize returns the last known terminal size, with a sane fallback for the
// first frame before the window size message arrives.
func (m *Model) screenSize() (int, int) {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	return w, h
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

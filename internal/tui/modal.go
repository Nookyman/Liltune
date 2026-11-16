package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"netease/internal/qr"
)

var modalStyle = lipgloss.NewStyle().
	Border(lipgloss.RoundedBorder()).
	BorderForeground(lipgloss.Color(colRed)).
	Padding(0, 1)

// renderLoginModal draws the QR login as a bordered popup that always fits the
// terminal: the code is generated for the space that is actually available, so
// it never spills over the window. Overflowing lines used to break the
// renderer's line accounting, which is why the code stayed on screen after a
// successful scan.
func (m *Model) renderLoginModal(url string) string {
	w, h := m.screenSize()

	// Box chrome: 2 border columns + 2 padding columns, plus a 1 column margin.
	boxW := w - 6
	if boxW > 52 {
		boxW = 52
	}
	if boxW < 10 {
		boxW = w - 4
	}
	if boxW < 8 {
		boxW = 8
	}
	innerW := boxW

	// Rows available for the popup itself (one spare line for the renderer).
	avail := h - 2
	// Fixed rows: 2 borders + title + status line.
	const chrome = 4
	// Optional rows: subtitle, spacer before the status line, key hint.
	const extras = 3

	qrText, ok, err := qr.Fit(url, innerW, avail-chrome-extras)
	if err != nil {
		return modalStyle.Width(boxW).Render(errStyle.Render("二维码生成失败: " + err.Error()))
	}
	if !ok {
		// Prefer a larger code over the optional rows before giving up.
		qrText, ok, err = qr.Fit(url, innerW, avail-chrome)
		if err != nil {
			return modalStyle.Width(boxW).Render(errStyle.Render("二维码生成失败: " + err.Error()))
		}
	}
	if !ok {
		// Last resort: draw the code alone, without the frame. A chainId login
		// URL needs a 41x41 code (21 text lines), which does not fit a stock
		// 24-line terminal together with a border and status line — but the
		// code itself still does.
		return m.renderBareQR(url)
	}

	var b strings.Builder
	b.WriteString(accentStyle.Render("扫码登录"))
	b.WriteString("\n")

	if !ok {
		// Report the terminal size the popup needs, not just the code size.
		minCols, minRows, _, _, _ := qr.Size(url)
		needCols, needRows := minCols+6, minRows+chrome+2
		if innerW >= 28 {
			b.WriteString(dimStyle.Render(fmt.Sprintf("终端太小，至少需要 %d 列 × %d 行", needCols, needRows)))
			b.WriteString("\n")
			b.WriteString(dimStyle.Render("请放大窗口，或按 Esc 取消"))
		} else {
			b.WriteString(dimStyle.Render(fmt.Sprintf("需要 %d×%d", needCols, needRows)))
			b.WriteString("\n")
			b.WriteString(dimStyle.Render("请放大窗口"))
		}
		return lipgloss.Place(w, h-1, lipgloss.Center, lipgloss.Center,
			modalStyle.Width(boxW).Render(b.String()))
	}

	// Spend whatever vertical slack is left, most useful row first: the scan
	// hint, then the key hints, then a spacer for breathing room.
	qrRows := strings.Count(strings.TrimRight(qrText, "\n"), "\n") + 1
	slack := avail - chrome - qrRows
	showSubtitle := slack >= 1
	showHint := slack >= 3
	showSpacer := slack >= 4
	showAltHint := slack >= 5

	if showSubtitle {
		b.WriteString(dimStyle.Render("用网易云音乐 App 或微信扫码"))
		b.WriteString("\n")
	}
	for _, line := range strings.Split(strings.TrimRight(qrText, "\n"), "\n") {
		pad := (innerW - ansi.StringWidth(line)) / 2
		b.WriteString(strings.Repeat(" ", maxInt(pad, 0)))
		b.WriteString(line)
		b.WriteString("\n")
	}
	if showSpacer {
		b.WriteString("\n")
	}
	b.WriteString(statusLine(m.engine.State.Message(), m.qrWaitSeconds()))
	if showHint {
		b.WriteString("\n")
		b.WriteString(hintStyle.Render("Esc 取消 · 扫码后在手机上确认"))
	}
	if showAltHint {
		b.WriteString("\n")
		b.WriteString(hintStyle.Render("/login password 账号密码 · /login browser 浏览器"))
	}

	box := modalStyle.Width(boxW).Render(b.String())
	return lipgloss.Place(w, h-1, lipgloss.Center, lipgloss.Center, box)
}

// renderBareQR draws just the code plus one hint line, for terminals that are
// too short for the bordered popup.
func (m *Model) renderBareQR(url string) string {
	w, h := m.screenSize()
	qrText, ok, err := qr.Fit(url, w-1, h-1)
	if err != nil || !ok {
		minCols, minRows, _, _, _ := qr.Size(url)
		// Keep each line inside the window: a truncated hint used to hide the
		// only actionable part of the message.
		lines := []string{
			dimStyle.Render(fmt.Sprintf("终端太小：需要 %d 列 × %d 行", minCols, minRows+1)),
			dimStyle.Render("请放大窗口"),
			hintStyle.Render("或用 /login browser 登录"),
		}
		kept := make([]string, 0, len(lines))
		for _, l := range lines {
			if ansi.StringWidth(l) <= w {
				kept = append(kept, l)
			}
		}
		if len(kept) == 0 {
			kept = []string{ansi.Truncate(dimStyle.Render("请放大窗口"), w, "")}
		}
		return fitScreen(strings.Join(kept, "\n"), w, h-1)
	}
	lines := strings.Split(strings.TrimRight(qrText, "\n"), "\n")
	lines = append(lines, "")
	lines = append(lines, hintStyle.Render("扫码后自动继续 · /login browser 浏览器登录 · Esc 取消"))
	return fitScreen(strings.Join(lines, "\n"), w, h-1)
}

// statusLine renders the login progress text shown under the QR code.
func statusLine(msg string, waited int) string {
	msg = strings.TrimSpace(msg)
	if msg == "" || strings.Contains(msg, "扫描") || strings.Contains(msg, "扫码") && !strings.Contains(msg, "已扫码") {
		if waited >= 5 {
			return dimStyle.Render(fmt.Sprintf("等待扫码… %ds", waited))
		}
		return dimStyle.Render("等待扫码…")
	}
	if isError(msg) {
		return errStyle.Render(strings.TrimPrefix(msg, "error:"))
	}
	return okStyle.Render(msg)
}

// qrWaitSeconds is how long the current QR code has been on screen.
func (m *Model) qrWaitSeconds() int {
	if m.qrSince.IsZero() {
		return 0
	}
	return int(time.Since(m.qrSince).Seconds())
}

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
// the renderer's bookkeeping always matches what the terminal displays. Lines
// wider than the terminal are what caused the stale QR leftovers.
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

package tui

import (
	"strings"

	"netease/internal/model"
)

// renderLyrics renders a window of lyric lines around the current playback
// position, shifted by a manual scroll offset (offset 0 = follow playback).
func renderLyrics(lines []model.LyricLine, pos float64, maxHeight, offset int) string {
	if len(lines) == 0 {
		return dimStyle.Render("(无歌词)")
	}
	if maxHeight < 1 {
		maxHeight = 10
	}
	if offset < 0 {
		offset = 0
	}

	idx := currentLyricIndex(lines, pos)
	if idx < 0 {
		// Untimed lyrics: manual scroll window.
		start := offset
		if start > len(lines)-1 {
			start = len(lines) - 1
		}
		end := start + maxHeight
		if end > len(lines) {
			end = len(lines)
		}
		var b strings.Builder
		b.WriteString(curLineStyle.Render("—— 歌词 ——"))
		for _, l := range lines[start:end] {
			b.WriteString("\n" + l.Text)
		}
		return b.String()
	}

	// Timed lyrics: window around the current line, shifted by the manual offset.
	center := idx + offset
	if center < 0 {
		center = 0
	}
	if center > len(lines)-1 {
		center = len(lines) - 1
	}
	half := maxHeight / 2
	start := center - half
	if start < 0 {
		start = 0
	}
	end := start + maxHeight
	if end > len(lines) {
		end = len(lines)
	}

	var b strings.Builder
	b.WriteString(curLineStyle.Render("—— 歌词 ——"))
	for i := start; i < end; i++ {
		line := lines[i].Text
		if i == idx {
			line = curLineStyle.Render("▶ " + line)
			if lines[i].Translation != "" {
				line += "\n" + dimStyle.Render("     "+lines[i].Translation)
			}
		} else {
			line = dimStyle.Render(line)
		}
		b.WriteString("\n" + line)
	}
	return b.String()
}

// currentLyricIndex returns the index of the line active at pos, or -1 when
// the lines carry no timing information.
func currentLyricIndex(lines []model.LyricLine, pos float64) int {
	idx := -1
	for i, l := range lines {
		if l.Time <= 0 {
			continue
		}
		if l.Time <= pos {
			idx = i
		} else {
			break
		}
	}
	return idx
}

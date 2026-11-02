package web

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"netease/internal/model"
)

// Lyrics extracts lyric text from the new player's full-screen view. Timed
// line-scrolling is a follow-up: the current SPA exposes lyrics mostly as plain
// text, so lines carry Time 0 (static display) unless LRC timestamps exist.
func (c *Controller) Lyrics(song model.Song) ([]model.LyricLine, error) {
	if song.ID == "" {
		return nil, nil
	}
	var text string
	err := c.eval(`var el = document.querySelector('[class*="lyric"], [class*="Lyric"], [class*="lrc"], [class*="Lyrics"]'); return el ? el.innerText : '';`, &text)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("no lyrics found")
	}
	return parseLyric(text), nil
}

var lrcRe = regexp.MustCompile(`^\[(\d{1,3}):(\d{1,2})(?:[.:](\d{1,3}))?\](.*)$`)

func parseLyric(text string) []model.LyricLine {
	var lines []model.LyricLine
	for _, raw := range strings.Split(text, "\n") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if m := lrcRe.FindStringSubmatch(raw); m != nil {
			min, _ := strconv.Atoi(m[1])
			sec, _ := strconv.Atoi(m[2])
			fracMs := 0
			if m[3] != "" {
				d, _ := strconv.Atoi(m[3])
				switch len(m[3]) {
				case 1:
					fracMs = d * 100
				case 2:
					fracMs = d * 10
				default:
					fracMs = d
				}
			}
			t := float64(min*60+sec) + float64(fracMs)/1000.0
			lines = append(lines, model.LyricLine{Time: t, Text: m[4]})
		} else {
			lines = append(lines, model.LyricLine{Time: 0, Text: raw})
		}
	}
	return lines
}

package model

import (
	"regexp"
	"strconv"
	"strings"
)

var lrcRe = regexp.MustCompile(`^\[(\d{1,3}):(\d{1,2})(?:[.:](\d{1,3}))?\](.*)$`)

// ParseLRC parses LRC-format lyric text into timestamped LyricLine values.
// Lines without a timestamp carry Time 0 (static display). Both the browser
// backend (DOM scrape) and the API backend (/lyric) feed text through here.
func ParseLRC(text string) []LyricLine {
	var lines []LyricLine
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
			lines = append(lines, LyricLine{Time: t, Text: m[4]})
		} else {
			lines = append(lines, LyricLine{Time: 0, Text: raw})
		}
	}
	return lines
}

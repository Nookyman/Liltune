package web

import (
	"fmt"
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
	return model.ParseLRC(text), nil
}

package web

import (
	"fmt"

	"netease/internal/model"
)

// AddToPlaylist adds a song to a playlist via the "收藏到歌单" button in the
// new player's full-screen view. Requires a logged-in session.
func (c *Controller) AddToPlaylist(song model.Song) error {
	if song.ID == "" {
		return fmt.Errorf("song has no id")
	}
	var ok bool
	if err := c.eval(`var b = find('button[title="收藏到歌单"]'); if(!b) return false; b.click(); return true;`, &ok); err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("add-to-playlist button not found (login required?)")
	}
	return nil
}

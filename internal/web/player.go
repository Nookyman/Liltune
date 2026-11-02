package web

import (
	"fmt"
	"time"

	"netease/internal/model"
)

const songURL = "https://music.163.com/#/song?id="

// Play navigates to the song page and clicks its "播放" button (inside the
// #g_iframe). The song ID comes from the public search API, so no in-page
// search is needed. NetEase now requires login for web playback, and many songs
// are copyright/region-blocked; both cases surface as a clear error instead of
// hanging.
func (c *Controller) Play(song model.Song) error {
	if song.ID == "" {
		return fmt.Errorf("song has no id")
	}
	c.currentID = song.ID

	if loggedIn, err := c.IsLoggedIn(); err == nil && !loggedIn {
		return fmt.Errorf("not logged in: run /login and scan the QR code first")
	}

	if err := c.navigate(songURL + song.ID); err != nil {
		return err
	}

	// Wait for the iframe to actually load THIS song's page (the previous song's
	// iframe lingers briefly, so just checking for a play button is not enough).
	if err := c.waitForIframePlay(song.ID, 15*time.Second); err != nil {
		return err
	}

	// Click "播放"; this loads the song into the bottom bar and starts playing.
	if err := c.clickIframePlay(); err != nil {
		return err
	}

	// Real playback feedback: the bottom bar flips to the pause button.
	return c.waitFor(selPlayPas, 15*time.Second)
}

// waitFor polls until a selector is present in the DOM or the timeout elapses.
func (c *Controller) waitFor(sel string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		var ok bool
		if err := c.eval(`return !!document.querySelector('`+sel+`');`, &ok); err == nil && ok {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for %s", sel)
}

// waitForIframePlay waits until the iframe has loaded the page for the given
// song ID and its play button is present. Checking the URL avoids clicking the
// previous song's lingering play button when switching tracks.
func (c *Controller) waitForIframePlay(songID string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		var ok bool
		err := c.eval(`
var f = document.querySelector('`+selIframe+`');
var d = f ? f.contentDocument : null;
if (!d) return false;
var m = (d.location.href || '').match(/[?&]id=(\d+)/);
if (!m || m[1] !== '`+songID+`') return false;
return !!d.querySelector('`+selIframePlay+`');
`, &ok)
		if err == nil && ok {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for song page (id=%s)", songID)
}

// clickIframePlay clicks the song page's "播放" button inside the iframe, or
// reports why the song cannot be played (copyright/region restriction).
func (c *Controller) clickIframePlay() error {
	var res struct {
		Clicked  bool   `json:"clicked"`
		Disabled bool   `json:"disabled"`
		Msg      string `json:"msg"`
	}
	err := c.eval(`
var f = document.querySelector('`+selIframe+`');
var d = f ? f.contentDocument : null;
var b = d ? d.querySelector('`+selIframePlay+`') : null;
if (!b) return {clicked:false, disabled:false, msg:'play button not found'};
if (/u-btni-play-dis/.test(b.className) || (b.getAttribute('title')||'').indexOf('版权') >= 0) {
  return {clicked:false, disabled:true, msg:(b.getAttribute('title')||'copyright restricted')};
}
b.click();
return {clicked:true, disabled:false, msg:''};
`, &res)
	if err != nil {
		return err
	}
	if res.Disabled || !res.Clicked {
		msg := res.Msg
		if msg == "" {
			msg = "play button unavailable"
		}
		return fmt.Errorf("cannot play: %s", msg)
	}
	return nil
}

// clickIcon clicks the element matching the given selector.
func (c *Controller) clickIcon(sel string) error {
	var ok bool
	if err := c.eval(`var el = document.querySelector('`+sel+`'); if(!el) return false; el.click(); return true;`, &ok); err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("control not found: %s", sel)
	}
	return nil
}

// Pause pauses playback (the pause icon is only present while playing).
func (c *Controller) Pause() error {
	if playing, _ := c.isPlaying(); !playing {
		return nil
	}
	return c.clickIcon(selPlayPas)
}

// Resume resumes playback (the play icon is only present while paused).
func (c *Controller) Resume() error {
	if playing, _ := c.isPlaying(); playing {
		return nil
	}
	return c.clickIcon(selPlayPly)
}

// TogglePlay toggles play/pause.
func (c *Controller) TogglePlay() error {
	if playing, _ := c.isPlaying(); playing {
		return c.clickIcon(selPlayPas)
	}
	return c.clickIcon(selPlayPly)
}

// Next advances to the next track.
func (c *Controller) Next() error {
	return c.clickIcon(selNextBtn)
}

// Previous goes back to the previous track.
func (c *Controller) Previous() error {
	return c.clickIcon(selPrevBtn)
}

// SetMode cycles the playback mode button until the desired mode is active.
func (c *Controller) SetMode(mode model.Mode) error {
	for i := 0; i < 4; i++ {
		cur, err := c.currentMode()
		if err != nil {
			return err
		}
		if cur == mode {
			return nil
		}
		if err := c.clickIcon(selModeBtn); err != nil {
			return err
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("could not set mode %s", mode)
}

func (c *Controller) currentMode() (model.Mode, error) {
	var m string
	err := c.eval(`var el = document.querySelector('`+selModeBtn+`'); var t = el ? ((el.getAttribute('title')||'') + ' ' + (el.className||'')) : ''; if(t.indexOf('单曲')>=0) return 'loopone'; if(t.indexOf('随机')>=0) return 'shuffle'; if(t.indexOf('顺序')>=0) return 'sequential'; return 'loop';`, &m)
	if err != nil {
		return "", err
	}
	return model.Mode(m), nil
}

// isPlaying reports whether the player is currently playing, by looking for the
// pause icon in the bottom bar.
func (c *Controller) isPlaying() (bool, error) {
	var b bool
	if err := c.eval(`return !!document.querySelector('`+selPlayPas+`');`, &b); err != nil {
		return false, err
	}
	return b, nil
}

// Status reads the real player state from the bottom bar: current song
// name/artist, progress, and playing state.
func (c *Controller) Status() (model.Status, error) {
	var st struct {
		Playing  bool    `json:"playing"`
		Position float64 `json:"position"`
		Duration float64 `json:"duration"`
		Name     string  `json:"name"`
		Artist   string  `json:"artist"`
	}
	err := c.eval(`
var playing = !!document.querySelector('`+selPlayPas+`');
var pos = 0, dur = 0, name = '', artist = '';
function toSec(t){ var m = t.match(/(\d{1,2}):(\d{2})/); return m ? (+m[1])*60 + (+m[2]) : 0; }
var timeEl = document.querySelector('`+selPlaybarTime+`');
if (timeEl) { var p = timeEl.innerText.split('/'); if (p.length >= 2) { pos = toSec(p[0]); dur = toSec(p[1]); } }
var nameEl = document.querySelector('`+selWordsName+`');
var byEl = document.querySelector('`+selWordsArtist+`');
if (nameEl) name = nameEl.innerText.trim();
if (byEl) artist = byEl.innerText.trim();
if (!name) { var w = document.querySelector('`+selWords+`'); if (w) name = w.innerText.trim(); }
return {playing: playing, position: pos, duration: dur, name: name, artist: artist};
`, &st)
	if err != nil {
		return model.Status{}, err
	}

	var song *model.Song
	if st.Name != "" {
		song = &model.Song{ID: c.currentID, Name: st.Name, Artists: st.Artist}
	}

	return model.Status{
		Playing:  st.Playing,
		Song:     song,
		Position: st.Position,
		Duration: st.Duration,
		Mode:     model.ModeLoop,
	}, nil
}

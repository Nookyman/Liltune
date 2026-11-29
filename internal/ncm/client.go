// Package ncm implements the music source: search, song URLs, lyrics, login and
// likes for NetEase Cloud Music, plus playback through a native player.
package ncm

import (
	"net/url"
)

// Client abstracts the music-source HTTP client. The only production
// implementation talks to music.163.com directly (internal/direct.Client); the
// interface exists so the Controller can be tested against a fake server.
type Client interface {
	Get(path string, q url.Values) ([]byte, error)
	Cookie() string
	SetCookie(cookie string)
}

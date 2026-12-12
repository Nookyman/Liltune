// Package model holds the domain types shared across all packages.
package model

// Song is a searchable/playable track.
type Song struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Artists  string  `json:"artists"`
	Album    string  `json:"album"`
	VIP      bool    `json:"vip"`
	Duration float64 `json:"duration,omitempty"` // seconds (0 = unknown)
}

// Playlist is a user playlist (歌单) summary.
type Playlist struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	TrackCount int    `json:"track_count"`
}

// Mode is the playback mode.
type Mode string

const (
	ModeSequential Mode = "sequential" // 顺序播放
	ModeShuffle    Mode = "shuffle"    // 随机播放
	ModeLoop       Mode = "loop"       // 列表循环
	ModeLoopOne    Mode = "loopone"    // 单曲循环
)

// ValidMode reports whether m is a known playback mode.
func ValidMode(m string) bool {
	switch Mode(m) {
	case ModeSequential, ModeShuffle, ModeLoop, ModeLoopOne:
		return true
	}
	return false
}

// Status is the current player status, populated from real web feedback.
type Status struct {
	PlaybackError string  `json:"playback_error,omitempty"`
	Playing       bool    `json:"playing"`
	Song          *Song   `json:"song"`
	Position      float64 `json:"position"` // seconds
	Duration      float64 `json:"duration"` // seconds
	LoggedIn      bool    `json:"logged_in"`
	Account       string  `json:"account,omitempty"` // display name of the logged-in user
	Mode          Mode    `json:"mode"`
}

// LyricLine is a single timestamped lyric line.
type LyricLine struct {
	Untimed     bool    `json:"-"`    // distinguish plain text from [00:00]
	Time        float64 `json:"time"` // seconds
	Text        string  `json:"text"`
	Translation string  `json:"translation,omitempty"` // optional translated line
}

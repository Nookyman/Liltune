// Package audio plays NetEase tracks on the local machine through a native
// media player (mpv or ffplay) instead of a browser <audio> element.
//
// Two reasons for owning playback here:
//   - Headless Chrome drives its audio clock at a fraction of real time, so
//     playback through it stutters and slows down. A native player keeps wall
//     clock and audio clock in sync.
//   - API mode then needs no browser at all, so the player runs on machines
//     that only have Firefox installed.
package audio

import "errors"

// ErrNoPlayer reports that no supported native player is installed.
var ErrNoPlayer = errors.New("no native audio player found (install mpv or ffmpeg/ffplay, or set audio.player_path)")

// Status is the real playback state reported by the native player.
type Status struct {
	Playing  bool
	Position float64 // seconds
	Duration float64 // seconds (0 when unknown)
	Finished bool    // the track ended on its own
}

// Player is a controllable native audio player.
type Player interface {
	// Name identifies the player, for logs and the UI ("mpv", "ffplay").
	Name() string
	// Play starts src (a local path or an http(s) URL), replacing any current
	// track. hintDuration is used when the player cannot read the duration
	// itself; pass 0 when unknown.
	Play(src string, hintDuration float64) error
	Pause() error
	Resume() error
	// Stop ends playback and releases the process resources.
	Stop() error
	Status() (Status, error)
	Close() error
}

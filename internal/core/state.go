// Package core wires the browser, web controller, command layer and state.
package core

import (
	"sync"

	"liltune/internal/model"
)

// StateManager is the single source of truth for the player state, shared by
// the terminal UI and the HTTP API. It is safe for concurrent use.
type StateManager struct {
	mu           sync.RWMutex
	status       model.Status
	results      []model.Song
	playlists    []model.Playlist
	lyrics       *lyricLoad
	lyricVisible bool
	message      string
	loginQR      string
	page         int
	pages        int
}

// NewStateManager returns an empty StateManager.
func NewStateManager() *StateManager { return &StateManager{} }

func (s *StateManager) Status() model.Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

func (s *StateManager) SetResults(r []model.Song) {
	s.mu.Lock()
	s.results = r
	s.mu.Unlock()
}

func (s *StateManager) Results() []model.Song {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Song, len(s.results))
	copy(out, s.results)
	return out
}

func (s *StateManager) SetPlaylists(p []model.Playlist) {
	s.mu.Lock()
	s.playlists = p
	s.mu.Unlock()
}

func (s *StateManager) Playlists() []model.Playlist {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Playlist, len(s.playlists))
	copy(out, s.playlists)
	return out
}

// A new song gets a new request. Late replies can only update their own
// request, never the lines for a newer selection.
type lyricLoad struct {
	done  chan struct{}
	lines []model.LyricLine
	err   error
}

func (s *StateManager) Lyrics() []model.LyricLine {
	_, lines, _ := s.Playback()
	return append([]model.LyricLine{}, lines...)
}

// Playback snapshots the title, clock and immutable lyrics together.
func (s *StateManager) Playback() (model.Status, []model.LyricLine, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.lyrics == nil {
		return s.status, nil, false
	}
	select {
	case <-s.lyrics.done:
		return s.status, s.lyrics.lines, false
	default:
		return s.status, nil, true
	}
}

func (s *StateManager) LyricVisible() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lyricVisible
}

// SetMessage stores a transient user-facing status line.
func (s *StateManager) SetMessage(msg string) {
	s.mu.Lock()
	s.message = msg
	s.mu.Unlock()
}

func (s *StateManager) Message() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.message
}

// SetLoginQR stores the pending login QR code for terminal display. An empty
// value clears it.
func (s *StateManager) SetLoginQR(qr string) {
	s.mu.Lock()
	s.loginQR = qr
	s.mu.Unlock()
}

// LoginQR returns the pending login QR code, or "" when none is pending.
func (s *StateManager) LoginQR() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loginQR
}

// SetPage stores the current search page number (1-based) and total pages.
func (s *StateManager) SetPage(page, pages int) {
	s.mu.Lock()
	s.page = page
	s.pages = pages
	s.mu.Unlock()
}

// Page returns the current search page number and total pages.
func (s *StateManager) Page() (int, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.page, s.pages
}

func (s *StateManager) setPlayback(st model.Status) *lyricLoad {
	s.mu.Lock()
	defer s.mu.Unlock()
	st.LoggedIn, st.Account = s.status.LoggedIn, s.status.Account
	previous := s.status.Song
	s.status = st
	if st.Song == nil || st.Song.ID == "" {
		s.lyrics = nil
		return nil
	}
	if previous != nil && previous.ID == st.Song.ID && s.lyrics != nil {
		return nil
	}
	s.lyrics = &lyricLoad{done: make(chan struct{})}
	return s.lyrics
}

func (s *StateManager) setLogin(ok bool, account string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status.LoggedIn, s.status.Account = ok, account
}

func (s *StateManager) setMode(mode model.Mode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status.Mode = mode
}

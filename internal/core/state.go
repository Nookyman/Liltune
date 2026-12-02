// Package core wires the browser, web controller, command layer and state.
package core

import (
	"sync"

	"netease/internal/model"
)

// StateManager is the single source of truth for the player state, shared by
// the terminal UI and the HTTP API. It is safe for concurrent use.
type StateManager struct {
	mu           sync.RWMutex
	status       model.Status
	results      []model.Song
	playlists    []model.Playlist
	lyrics       []model.LyricLine
	lyricVisible bool
	message      string
	loginQR      string
	page         int
	pages        int
}

// NewStateManager returns an empty StateManager.
func NewStateManager() *StateManager { return &StateManager{} }

func (s *StateManager) SetStatus(st model.Status) {
	s.mu.Lock()
	s.status = st
	s.mu.Unlock()
}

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

func (s *StateManager) SetLyrics(l []model.LyricLine) {
	s.mu.Lock()
	s.lyrics = l
	s.mu.Unlock()
}

func (s *StateManager) Lyrics() []model.LyricLine {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.LyricLine, len(s.lyrics))
	copy(out, s.lyrics)
	return out
}

func (s *StateManager) SetLyricVisible(v bool) {
	s.mu.Lock()
	s.lyricVisible = v
	s.mu.Unlock()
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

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
	lyrics       []model.LyricLine
	lyricVisible bool
	message      string
	loginQR      string
	page         int
	pages        int
	rev          uint64
}

// NewStateManager returns an empty StateManager.
func NewStateManager() *StateManager { return &StateManager{} }

// Rev returns a monotonically increasing counter, bumped on every mutation.
// Callers can use it to detect changes cheaply.
func (s *StateManager) Rev() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.rev
}

func (s *StateManager) SetStatus(st model.Status) {
	s.mu.Lock()
	s.status = st
	s.rev++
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
	s.rev++
	s.mu.Unlock()
}

func (s *StateManager) Results() []model.Song {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Song, len(s.results))
	copy(out, s.results)
	return out
}

func (s *StateManager) SetLyrics(l []model.LyricLine) {
	s.mu.Lock()
	s.lyrics = l
	s.rev++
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
	s.rev++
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
	s.rev++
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
	s.rev++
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
	s.rev++
	s.mu.Unlock()
}

// Page returns the current search page number and total pages.
func (s *StateManager) Page() (int, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.page, s.pages
}

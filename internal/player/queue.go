// Package player holds the local play queue that maps search results to songs.
package player

import "netease/internal/model"

// Queue is an ordered list of songs plus a current index. It mirrors the search
// results so that /play <n> and /playlist can resolve indices to songs.
// In api mode the queue also drives next/previous/mode; in browser mode the web
// player does.
type Queue struct {
	songs []model.Song
	index int // 0-based current index
}

// NewQueue returns an empty queue.
func NewQueue() *Queue { return &Queue{index: -1} }

// SetSongs replaces the queue contents and resets the current index.
func (q *Queue) SetSongs(songs []model.Song) {
	q.songs = songs
	q.index = -1
}

// SongAt returns the song at a 1-based position.
func (q *Queue) SongAt(pos int) (model.Song, bool) {
	i := pos - 1
	if i < 0 || i >= len(q.songs) {
		return model.Song{}, false
	}
	return q.songs[i], true
}

// SetCurrent sets the current index from a 1-based position.
func (q *Queue) SetCurrent(pos int) {
	if pos >= 1 && pos <= len(q.songs) {
		q.index = pos - 1
	}
}

// Current returns the current song, if any.
func (q *Queue) Current() (model.Song, bool) {
	if q.index < 0 || q.index >= len(q.songs) {
		return model.Song{}, false
	}
	return q.songs[q.index], true
}

// CurrentIndex returns the 0-based current index, or -1 when none is set.
func (q *Queue) CurrentIndex() int { return q.index }

// List returns a copy of the queue contents.
func (q *Queue) List() []model.Song {
	out := make([]model.Song, len(q.songs))
	copy(out, q.songs)
	return out
}

// Length returns the number of songs in the queue.
func (q *Queue) Length() int { return len(q.songs) }

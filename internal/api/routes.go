package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"liltune/internal/core"
)

func (s *Server) register(mux *http.ServeMux) {
	mux.HandleFunc("/api/command", s.handleCommand)
	mux.HandleFunc("/api/search", s.handleSearch)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/lyrics", s.handleLyrics)
	mux.HandleFunc("/api/playlist", s.handlePlaylist)
	mux.HandleFunc("/api/health", s.handleHealth)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "data": data})
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"ok": false, "error": msg})
}

// handleCommand runs an arbitrary slash command (same grammar as the TUI).
func (s *Server) handleCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	var req struct {
		Command string `json:"command"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	msg, err := s.engine.Cmds.Execute(req.Command)
	if err != nil {
		if errors.Is(err, core.ErrQuit) {
			fail(w, http.StatusBadRequest, "quit is a terminal-only command")
			return
		}
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, msg)
}

// handleSearch runs a search and returns the structured song list.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if q == "" {
		fail(w, http.StatusBadRequest, "missing query parameter q")
		return
	}
	if _, err := s.engine.Cmds.Execute("/search " + q); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, s.engine.State.Results())
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	ok(w, s.engine.State.Status())
}

func (s *Server) handleLyrics(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]any{
		"lines":   s.engine.State.Lyrics(),
		"visible": s.engine.State.LyricVisible(),
	})
}

func (s *Server) handlePlaylist(w http.ResponseWriter, r *http.Request) {
	ok(w, s.engine.Queue.List())
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ok(w, "liltune")
}

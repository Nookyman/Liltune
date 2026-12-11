// Package api exposes the Go core over a local HTTP JSON API, which the Python
// SDK and other tools call. It shares the same Engine (browser, state) as the TUI.
package api

import (
	"log"
	"net"
	"net/http"

	"liltune/internal/core"
)

// Server is the local HTTP API server.
type Server struct {
	engine *core.Engine
	addr   string
	srv    *http.Server
	ln     net.Listener
}

// NewServer builds a Server for the engine listening on addr.
func NewServer(engine *core.Engine, addr string) *Server {
	return &Server{engine: engine, addr: addr}
}

// Start binds the address and begins serving in the background.
func (s *Server) Start() error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	s.ln = ln
	mux := http.NewServeMux()
	s.register(mux)
	s.srv = &http.Server{Handler: mux}
	go func() {
		if err := s.srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("api server: %v", err)
		}
	}()
	return nil
}

// Close shuts the server down.
func (s *Server) Close() {
	if s.srv != nil {
		_ = s.srv.Close()
	}
}

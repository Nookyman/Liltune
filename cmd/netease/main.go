// Command netease is the terminal agent for NetEase Cloud Music.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"

	"netease/internal/api"
	"netease/internal/browser"
	"netease/internal/config"
	"netease/internal/core"
	"netease/internal/store"
	"netease/internal/tui"
)

func main() {
	configPath := flag.String("config", "", "path to config.yaml")
	apiOnly := flag.Bool("api-only", false, "run only the HTTP API (no terminal UI)")
	headless := flag.Bool("headless", false, "force a headless browser (no window)")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if *headless {
		cfg.Browser.Headless = true
	}

	_, dataDir, _ := config.Paths()

	info, err := browser.Resolve(cfg.Browser.Type, cfg.Browser.ExecutablePath)
	if err != nil {
		log.Fatalf("resolve browser: %v", err)
	}
	log.Printf("browser: %s (%s)", info.Name, info.Path)

	userDataDir := cfg.Browser.UserDataDir
	if userDataDir == "" {
		userDataDir = filepath.Join(dataDir, "browser")
	}

	// Optional persistence. Failure is non-fatal.
	var st *store.Store
	if db, err := store.Open(filepath.Join(dataDir, "netease.db")); err != nil {
		log.Printf("warning: store unavailable: %v", err)
	} else {
		st = db
		defer st.Close()
	}

	engine := core.NewEngine(cfg, info, userDataDir)
	if st != nil {
		engine.SetStore(st)
		engine.RestoreQueue()
	}

	if err := engine.Start(context.Background()); err != nil {
		log.Fatalf("start engine: %v", err)
	}
	defer engine.Close()

	if cfg.API.Enabled {
		srv := api.NewServer(engine, cfg.API.Address)
		if err := srv.Start(); err != nil {
			log.Printf("warning: HTTP API not started: %v", err)
		} else {
			log.Printf("HTTP API: http://%s", cfg.API.Address)
		}
	}

	if *apiOnly {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		log.Printf("running in API-only mode; press Ctrl+C to exit")
		<-ctx.Done()
		return
	}

	p := tea.NewProgram(tui.New(engine), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		log.Fatalf("run TUI: %v", err)
	}
}

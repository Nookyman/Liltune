// Command netease is the terminal player for NetEase Cloud Music.
//
// It runs in two modes:
//
//	api     — data (search/urls/lyrics/login) comes from a NetEaseCloudMusicApi
//	          server; audio is played by a native player (mpv/ffplay), so no
//	          browser is needed at all.
//	browser — chromedp drives music.163.com in a Chromium-based browser.
//
// The mode can be chosen per run with --mode, or left as "auto" to pick
// whatever this machine supports.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"netease/internal/api"
	"netease/internal/audio"
	"netease/internal/browser"
	"netease/internal/config"
	"netease/internal/core"
	"netease/internal/store"
	"netease/internal/tui"
)

// version is stamped at build time: -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	configPath := flag.String("config", "", "path to config.yaml (default: OS config dir)")
	mode := flag.String("mode", "", "backend mode: auto | api | browser (overrides the config file)")
	browserType := flag.String("browser", "", "browser type: auto | chrome | chromium | edge | brave")
	apiOnly := flag.Bool("api-only", false, "run only the local HTTP API (no terminal UI)")
	headless := flag.Bool("headless", false, "force a headless browser (browser mode)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Usage = usage
	flag.Parse()

	if *showVersion {
		fmt.Println("netease", version)
		return
	}

	cfg, cfgFile, err := config.LoadFile(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if *headless {
		cfg.Browser.Headless = true
	}
	if *browserType != "" {
		cfg.Browser.Type = *browserType
	}
	// --mode wins over the config file; the env var is handy for launchers.
	if *mode == "" {
		*mode = os.Getenv("NETEASE_MODE")
	}
	if *mode != "" {
		norm := config.NormalizeMode(*mode)
		if norm == "" {
			log.Fatalf("invalid --mode %q (want auto|api|browser; http/web are aliases of browser)", *mode)
		}
		cfg.Backend.Mode = norm
	}

	configDir, dataDir, cacheDir := config.Paths()
	for _, dir := range []string{configDir, dataDir, cacheDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Printf("warning: cannot create %s: %v", dir, err)
		}
	}

	// What does this machine actually have?
	info, browserErr := browser.Resolve(cfg.Browser.Type, cfg.Browser.ExecutablePath)
	players := audio.Available()
	hasServer := probeServer(cfg.Backend.BaseURL)

	resolved := cfg.ResolveMode(info != nil, len(players) > 0, hasServer)
	if err := explainSetup(resolved, info, browserErr, players, hasServer, cfg, cfgFile); err != nil {
		log.Fatalf("%v", err)
	}
	cfg.Backend.Mode = resolved

	// Optional persistence. Failure is not fatal.
	var st *store.Store
	if db, err := store.Open(filepath.Join(dataDir, "netease.db")); err != nil {
		log.Printf("warning: store unavailable: %v", err)
	} else {
		st = db
		defer st.Close()
	}

	engine, err := core.NewEngine(cfg, info, dataDir, cacheDir)
	if err != nil {
		log.Fatalf("init engine: %v", err)
	}
	if st != nil {
		engine.SetStore(st)
		engine.RestoreQueue()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := engine.Start(ctx); err != nil {
		log.Fatalf("start engine: %v", err)
	}
	defer engine.Close()

	if cfg.API.Enabled {
		srv := api.NewServer(engine, cfg.API.Address)
		if err := srv.Start(); err != nil {
			log.Printf("warning: HTTP API not started: %v", err)
		}
	}

	if *apiOnly {
		log.Printf("running in API-only mode; press Ctrl+C to exit")
		<-ctx.Done()
		return
	}

	// A TUI needs a real terminal; tell the user instead of failing with a
	// cryptic "could not open a new TTY".
	if fi, err := os.Stdout.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		log.Printf("stdout is not a terminal: run netease in a real terminal, " +
			"or use --api-only for headless use (HTTP API + Python SDK)")
		return
	}

	p := tea.NewProgram(tui.New(engine), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		log.Fatalf("run TUI: %v", err)
	}
}

// explainSetup logs what the app is about to do and returns an error when the
// chosen mode cannot work on this machine, with the fix in the message.
func explainSetup(mode string, info *browser.Info, browserErr error, players []string,
	hasServer bool, cfg *config.Config, cfgFile string) error {

	browserDesc := "none"
	if info != nil {
		browserDesc = fmt.Sprintf("%s (%s)", info.Name, info.Path)
	}
	playerDesc := "none"
	if len(players) > 0 {
		playerDesc = strings.Join(players, "/")
	}
	serverDesc := "unreachable"
	if hasServer {
		serverDesc = cfg.Backend.BaseURL
	}
	log.Printf("mode=%s · player=%s · server=%s · browser=%s", mode, playerDesc, serverDesc, browserDesc)
	if cfgFile == "" {
		log.Printf("no config file yet; defaults are in use (create %s to customise)",
			filepath.Join(mustConfigDir(), "config.yaml"))
	} else {
		log.Printf("config: %s", cfgFile)
	}

	switch mode {
	case "api":
		if len(players) == 0 {
			if info == nil {
				return fmt.Errorf("api mode needs a native player (mpv/ffplay) or a Chromium browser as audio sink: install mpv or ffmpeg (ffplay), or run with --mode browser")
			}
			log.Printf("warning: no native player found — audio falls back to the Chrome <audio> sink (slower; headless Chrome plays at ~half speed)")
		}
		if !hasServer {
			log.Printf("warning: no NetEaseCloudMusicApi server at %s — start one with "+
				"`cd api-enhanced && PORT=3000 node app.js`, or set backend.base_url", cfg.Backend.BaseURL)
		}
	case "browser":
		if info == nil {
			if browserErr != nil {
				log.Printf("browser: %v", browserErr)
			}
			return fmt.Errorf("browser mode needs Chrome/Chromium/Edge/Brave: %w", browser.ErrNotFound)
		}
	default:
		return fmt.Errorf("no usable setup found: install a Chromium browser for browser mode " +
			"(simplest), or install mpv/ffplay and run a NetEaseCloudMusicApi server for api mode")
	}
	return nil
}

// probeServer reports whether an HTTP service answers at baseURL (fast TCP
// probe only; the API is queried for real by the backend).
func probeServer(baseURL string) bool {
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" {
		return false
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "80")
	}
	conn, err := net.DialTimeout("tcp", host, 400*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func mustConfigDir() string {
	d, _, _ := config.Paths()
	return d
}

func usage() {
	out := flag.CommandLine.Output()
	fmt.Fprintf(out, `netease %s — NetEase Cloud Music in your terminal

Usage:
  netease [flags]

Modes (music source + audio output):
  api      use a NetEaseCloudMusicApi server, play with mpv/ffplay (no browser)
  browser  drive music.163.com in Chrome/Chromium/Edge/Brave (driver built in)
  auto     pick the best working option for this machine (default)

Flags:
`, version)
	flag.PrintDefaults()
	fmt.Fprintf(out, `
Examples:
  netease                     # auto: browser if Chrome exists, else api
  netease --mode api          # force API mode (needs an API server + mpv/ffplay)
  netease --mode browser      # force browser mode (needs Chrome/Chromium/Edge/Brave)
  netease --mode http         # same as --mode browser
  netease --api-only          # headless HTTP API on %s for scripts/SDKs
  netease --version
`, "127.0.0.1:8899")
}

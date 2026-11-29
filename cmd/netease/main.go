// Command netease is a terminal player for NetEase Cloud Music.
//
// It talks to music.163.com directly (search, song URLs, lyrics, login) and
// plays audio through a native player (mpv/ffplay). No browser and no separate
// API server are needed.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"netease/internal/api"
	"netease/internal/audio"
	"netease/internal/browser"
	"netease/internal/config"
	"netease/internal/core"
	"netease/internal/direct"
	"netease/internal/ncm"
	"netease/internal/player"
	"netease/internal/store"
	"netease/internal/tui"
)

// version is stamped at build time: -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	configPath := flag.String("config", "", "path to config.yaml (default: OS config dir)")
	apiOnly := flag.Bool("api-only", false, "run only the local HTTP API (no terminal UI)")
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

	configDir, dataDir, cacheDir := config.Paths()
	for _, dir := range []string{configDir, dataDir, cacheDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Printf("warning: cannot create %s: %v", dir, err)
		}
	}
	if cfgFile == "" {
		log.Printf("no config file yet; defaults are in use (create %s to customise)",
			filepath.Join(configDir, "config.yaml"))
	} else {
		log.Printf("config: %s", cfgFile)
	}

	// Audio output: a native player is required (mpv recommended, or ffplay).
	pl, err := audio.Resolve(audio.Options{
		Player: cfg.Backend.Player,
		Path:   cfg.Backend.PlayerPath,
		Args:   cfg.Backend.PlayerArgs,
	})
	if err != nil {
		if errors.Is(err, audio.ErrNoPlayer) {
			log.Fatalf("未找到音频播放器：请安装 mpv（推荐）或 ffmpeg/ffplay。\n" +
				"  Linux/Windows 可直接运行仓库里的 install.sh / install.ps1 自动安装；\n" +
				"  或手动：sudo apt install mpv  /  winget install mpv")
		}
		log.Fatalf("audio player: %v", err)
	}
	log.Printf("audio: %s player", pl.Name())

	cacheDirAudio := cfg.Backend.CacheDir
	if cacheDirAudio == "" {
		cacheDirAudio = filepath.Join(cacheDir, "audio")
	}
	cache, err := audio.NewCache(cacheDirAudio)
	if err != nil {
		log.Fatalf("audio cache: %v", err)
	}

	// Optional persistence (queue, login cookie). Failure is not fatal.
	var st *store.Store
	if db, err := store.Open(filepath.Join(dataDir, "netease.db")); err != nil {
		log.Printf("warning: store unavailable: %v", err)
	} else {
		st = db
		defer st.Close()
	}

	queue := player.NewQueue()
	ctrl := ncm.NewController(cfg.Backend.Level, filepath.Join(dataDir, "ncm_cookie"), cfg.Debug, queue, direct.NewClient())
	ctrl.ConfigureAudio(pl, cache, cfg.Backend.Prefetch)

	// 启动时自动登录：已登录直接进入；未登录则自动弹出浏览器登录页，登录成功后
	// 自动保存登录态，下次启动直接进入（不再要求扫码或手动复制 cookie）。
	if ok, err := ctrl.IsLoggedIn(); err != nil || !ok {
		log.Printf("未登录：正在打开浏览器登录页，请在浏览器里完成登录...")
		info, err := browser.Resolve("auto", "")
		if err != nil {
			log.Fatalf("自动登录需要 Chrome/Edge 浏览器（%v）。请安装一个后重试，或用 /login cookie 手动登录", err)
		}
		mgr := browser.NewManager(info, false, filepath.Join(dataDir, "browser"), cfg.Debug)
		loginCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		cookie, lerr := browser.Login(loginCtx, mgr, 5*time.Minute)
		cancel()
		mgr.Close()
		if lerr != nil {
			log.Fatalf("浏览器登录失败: %v", lerr)
		}
		if err := ctrl.ImportCookie(cookie); err != nil {
			log.Fatalf("登录 cookie 无效: %v", err)
		}
		log.Printf("登录成功，登录态已保存，下次启动自动登录 ✓")
	}

	engine := core.NewEngine(cfg, ctrl, queue)
	if st != nil {
		engine.SetStore(st)
		engine.RestoreQueue()
	}

	// 让 /login 命令也能触发浏览器登录（默认启动时已自动处理登录）。
	engine.Cmds.SetBrowserLogin(func(ctx context.Context, timeout time.Duration) (string, error) {
		info, err := browser.Resolve("auto", "")
		if err != nil {
			return "", err
		}
		mgr := browser.NewManager(info, false, filepath.Join(dataDir, "browser"), cfg.Debug)
		defer mgr.Close()
		return browser.Login(ctx, mgr, timeout)
	})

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

func usage() {
	out := flag.CommandLine.Output()
	fmt.Fprintf(out, `netease %s — NetEase Cloud Music in your terminal

Usage:
  netease [flags]

Flags:
`, version)
	flag.PrintDefaults()
	fmt.Fprintf(out, `
Examples:
  netease                  # start the terminal UI
  netease --api-only       # headless HTTP API on %s for scripts/SDKs
  netease --version
`, "127.0.0.1:8899")
}

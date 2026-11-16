// Package backend defines the music-source/audio-output abstraction and the
// factory that selects between the browser backend (chromedp automation of
// music.163.com) and the API backend (a NetEaseCloudMusicApi server).
package backend

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"

	"netease/internal/audio"
	"netease/internal/browser"
	"netease/internal/config"
	"netease/internal/model"
	"netease/internal/ncm"
	"netease/internal/player"
	"netease/internal/web"
)

// Backend is the interface the core depends on. Both implementations share
// the same command grammar; only the data source and audio output differ.
type Backend interface {
	SetContext(ctx context.Context)
	Search(keyword string) ([]model.Song, error)
	SearchNext() ([]model.Song, error)
	SearchPrev() ([]model.Song, error)
	SearchPageInfo() (page, pages int)
	Play(song model.Song) error
	Pause() error
	Resume() error
	Next() error
	Previous() error
	SetMode(mode model.Mode) error
	Status() (model.Status, error)
	Lyrics(song model.Song) ([]model.LyricLine, error)
	AddToPlaylist(song model.Song) error
	// LoginQR returns the URL to encode as a login QR code (the TUI renders it
	// at the current terminal size, so the code always fits the window).
	LoginQR() (string, error)
	PollQRLogin() (string, error)
	LoginPassword(account, password string) error
	IsLoggedIn() (bool, error)
	ReloadHome() error
	// NeedsBrowser reports whether this backend drives a browser at all.
	NeedsBrowser() bool
	// Close releases backend resources (native player, browser session).
	Close() error
}

// AccountNamer is implemented by backends that can report the logged-in user's
// display name, used by the UI's login indicator.
type AccountNamer interface {
	AccountName() string
}

// CookieImporter is implemented by backends that can adopt a session cookie
// obtained elsewhere — from a browser login or pasted by the user.
type CookieImporter interface {
	ImportCookie(cookie string) error
}

// New builds the backend selected by cfg.Backend.Mode. dataDir is the XDG
// data directory (used by the API backend to persist the login cookie);
// cacheDir hosts downloaded tracks; queue is the shared play queue (the API
// backend advances it on next/prev).
//
// In API mode a native audio player is preferred: it needs no browser, so the
// player works on machines with only Firefox installed, and it plays from a
// local file at real-time speed (a headless Chrome <audio> sink does not).
func New(cfg *config.Config, mgr *browser.Manager, queue *player.Queue, dataDir, cacheDir string) (Backend, error) {
	switch config.NormalizeMode(cfg.Backend.Mode) {
	case "auto":
		return nil, fmt.Errorf("backend.mode %q must be resolved before backend.New (see config.ResolveMode)", cfg.Backend.Mode)
	case "browser":
		return web.NewController(mgr, cfg.Debug), nil
	case "api":
		ctrl := ncm.NewController(mgr, cfg.Backend.BaseURL, cfg.Backend.Level, cookiePath(dataDir), cfg.Debug, queue)

		pl, err := audio.Resolve(audio.Options{
			Player: cfg.Backend.Player,
			Path:   cfg.Backend.PlayerPath,
			Args:   cfg.Backend.PlayerArgs,
		})
		if err != nil {
			if !errors.Is(err, audio.ErrNoPlayer) {
				return nil, fmt.Errorf("audio player: %w", err)
			}
			log.Printf("audio: no native player found (install mpv or ffmpeg/ffplay); " +
				"falling back to the browser <audio> sink, which needs Chromium")
			return ctrl, nil
		}

		dir := cfg.Backend.CacheDir
		if dir == "" && cacheDir != "" {
			dir = filepath.Join(cacheDir, "audio")
		}
		cache, err := audio.NewCache(dir)
		if err != nil {
			return nil, err
		}
		ctrl.ConfigureAudio(pl, cache, cfg.Backend.Prefetch)
		log.Printf("audio: %s player, cache %s", pl.Name(), cache.Dir())
		return ctrl, nil
	default:
		return nil, fmt.Errorf("unknown backend.mode %q (want browser|api)", cfg.Backend.Mode)
	}
}

func cookiePath(dataDir string) string {
	if dataDir == "" {
		return ""
	}
	return dataDir + "/ncm_cookie"
}

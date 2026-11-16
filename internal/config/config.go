// Package config loads YAML configuration and resolves XDG paths.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// BrowserConfig controls browser detection and launch.
type BrowserConfig struct {
	Type           string `yaml:"type"`            // auto | chrome | chromium | edge
	ExecutablePath string `yaml:"executable_path"` // override the detected binary
	UserDataDir    string `yaml:"user_data_dir"`   // empty -> use XDG data dir
	Headless       bool   `yaml:"headless"`        // v1 uses a visible browser
	StartupURL     string `yaml:"startup_url"`
}

// APIConfig controls the local HTTP API (Python SDK entry point).
type APIConfig struct {
	Enabled bool   `yaml:"enabled"`
	Address string `yaml:"address"` // e.g. 127.0.0.1:8899
}

// BackendConfig selects the music source: browser automation of music.163.com,
// or a NetEaseCloudMusicApi (api-enhanced) server.
type BackendConfig struct {
	Mode    string `yaml:"mode"`     // browser | api
	BaseURL string `yaml:"base_url"` // NetEaseCloudMusicApi server, e.g. http://127.0.0.1:3000
	Level   string `yaml:"level"`    // standard | exhigh | lossless | hires | jyeffect | ...

	// Audio output (api mode). "auto" prefers mpv, then ffplay; "browser" keeps
	// the Chromium <audio> sink (needs a Chromium browser, and headless Chrome
	// plays slowly). With a native player no browser is needed at all.
	Player     string   `yaml:"player"`
	PlayerPath string   `yaml:"player_path"` // override the player binary
	PlayerArgs []string `yaml:"player_args"` // extra args, e.g. ["--ao=alsa"]
	CacheDir   string   `yaml:"cache_dir"`   // empty -> ~/.cache/netease/audio
	Prefetch   bool     `yaml:"prefetch"`    // download the next track in advance
}

// Config is the top-level configuration.
type Config struct {
	Browser BrowserConfig `yaml:"browser"`
	API     APIConfig     `yaml:"api"`
	Backend BackendConfig `yaml:"backend"`
	Debug   bool          `yaml:"debug"`
}

// Default returns a Config with sensible defaults.
func Default() *Config {
	return &Config{
		Browser: BrowserConfig{
			Type:        "auto",
			UserDataDir: "",
			Headless:    false,
			StartupURL:  "https://music.163.com/st/webplayer",
		},
		API: APIConfig{Enabled: true, Address: "127.0.0.1:8899"},
		Backend: BackendConfig{
			Mode:     "auto",
			BaseURL:  "http://127.0.0.1:3000",
			Level:    "standard",
			Player:   "auto",
			Prefetch: true,
		},
		Debug: false,
	}
}

// Paths returns the per-OS config, data and cache directories.
//
//	Linux:   ~/.config/netease, ~/.local/share/netease (legacy) or <config>/data, ~/.cache/netease
//	macOS:   ~/Library/Application Support/netease[/data], ~/Library/Caches/netease
//	Windows: %AppData%\netease[\data], %LocalAppData%\netease
func Paths() (configDir, dataDir, cacheDir string) {
	configDir = filepath.Join(userConfigDir(), "netease")
	cacheDir = filepath.Join(userCacheDir(), "netease")
	dataDir = filepath.Join(configDir, "data")

	// Keep an existing XDG data directory (login cookie, queue, browser
	// profile) so upgrades don't log users out.
	if legacy := legacyDataDir(); legacy != "" {
		if st, err := os.Stat(legacy); err == nil && st.IsDir() {
			dataDir = legacy
		}
	}
	return configDir, dataDir, cacheDir
}

// userConfigDir returns the OS config root, falling back to a home-relative
// directory when the platform lookup fails.
func userConfigDir() string {
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return d
	}
	return filepath.Join(home(), ".config")
}

// userCacheDir returns the OS cache root.
func userCacheDir() string {
	if d, err := os.UserCacheDir(); err == nil && d != "" {
		return d
	}
	return filepath.Join(home(), ".cache")
}

// legacyDataDir is the pre-multi-platform location (<XDG_DATA_HOME>/netease).
func legacyDataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "netease")
	}
	return filepath.Join(home(), ".local", "share", "netease")
}

// NormalizeMode maps user-facing aliases onto the canonical mode names:
// "auto", "api" or "browser" ("web"/"http"/"html" mean browser mode). It
// returns "" for anything unknown.
func NormalizeMode(m string) string {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "", "auto":
		return "auto"
	case "api", "api-enhanced", "server":
		return "api"
	case "browser", "web", "html", "http", "chrome":
		return "browser"
	}
	return ""
}

// ValidMode reports whether m is a known backend mode (or an alias).
func ValidMode(m string) bool { return NormalizeMode(m) != "" }

// ResolveMode turns "auto" into a concrete backend mode based on what this
// machine actually has. hasServer means the API server answered a probe.
func (c *Config) ResolveMode(hasBrowser, hasPlayer, hasServer bool) string {
	switch NormalizeMode(c.Backend.Mode) {
	case "api":
		return "api"
	case "browser":
		return "browser"
	}
	// auto: the API server gives the best playback quality, but only when a
	// native player exists to output the audio.
	if hasPlayer && hasServer {
		return "api"
	}
	if hasBrowser {
		return "browser"
	}
	if hasPlayer {
		return "api" // the server may be on another machine; Start will report
	}
	return "" // nothing usable: the caller reports what to install
}

// Load reads the config file at path (or the default OS location when empty).
// A missing file falls back to defaults.
func Load(path string) (*Config, error) {
	cfg, _, err := LoadFile(path)
	return cfg, err
}

// LoadFile is Load but also reports which file was read (empty when the app is
// running on defaults, which is the first-run case).
func LoadFile(path string) (*Config, string, error) {
	cfg := Default()
	if path == "" {
		configDir, _, _ := Paths()
		path = filepath.Join(configDir, "config.yaml")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, "", nil
		}
		return nil, "", err
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, "", fmt.Errorf("parse config %s: %w", path, err)
	}
	return cfg, path, nil
}

func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

// Package config loads YAML configuration and resolves per-OS paths.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// APIConfig controls the local HTTP API (Python SDK entry point).
type APIConfig struct {
	Enabled bool   `yaml:"enabled"`
	Address string `yaml:"address"` // e.g. 127.0.0.1:8899
}

// BackendConfig controls the music source quality and audio output.
type BackendConfig struct {
	Level      string   `yaml:"level"`       // standard | exhigh | lossless | hires | jymaster | ...
	Player     string   `yaml:"player"`      // auto | mpv | ffplay
	PlayerPath string   `yaml:"player_path"` // override the player binary
	PlayerArgs []string `yaml:"player_args"` // extra args, e.g. ["--ao=alsa"]
	CacheDir   string   `yaml:"cache_dir"`   // empty -> <cache dir>/liltune/audio
	Prefetch   bool     `yaml:"prefetch"`    // download the next track in advance
}

// Config is the top-level configuration.
type Config struct {
	API     APIConfig     `yaml:"api"`
	Backend BackendConfig `yaml:"backend"`
	Debug   bool          `yaml:"debug"`
}

// Default returns a Config with sensible defaults.
func Default() *Config {
	return &Config{
		API: APIConfig{Enabled: true, Address: "127.0.0.1:8899"},
		Backend: BackendConfig{
			Level:    "standard",
			Player:   "auto",
			Prefetch: true,
		},
		Debug: false,
	}
}

// Paths returns the per-OS config, data and cache directories.
//
//	Linux:   ~/.config/liltune, ~/.local/share/liltune (legacy) or <config>/data, ~/.cache/liltune
//	macOS:   ~/Library/Application Support/liltune[/data], ~/Library/Caches/liltune
//	Windows: %AppData%\liltune[\data], %LocalAppData%\liltune
func Paths() (configDir, dataDir, cacheDir string) {
	configDir = filepath.Join(userConfigDir(), "liltune")
	cacheDir = filepath.Join(userCacheDir(), "liltune")
	dataDir = filepath.Join(configDir, "data")

	// Keep an existing XDG data directory (login cookie, queue) so upgrades don't
	// log users out.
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

// legacyDataDir is the pre-multi-platform location (<XDG_DATA_HOME>/liltune).
func legacyDataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "liltune")
	}
	return filepath.Join(home(), ".local", "share", "liltune")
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

// Package config loads YAML configuration and resolves XDG paths.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// BrowserConfig controls browser detection and launch.
type BrowserConfig struct {
	Type           string `yaml:"type"`             // auto | chrome | chromium | edge
	ExecutablePath string `yaml:"executable_path"`  // override the detected binary
	UserDataDir    string `yaml:"user_data_dir"`    // empty -> use XDG data dir
	Headless       bool   `yaml:"headless"`         // v1 uses a visible browser
	StartupURL     string `yaml:"startup_url"`
}

// APIConfig controls the local HTTP API (Python SDK entry point).
type APIConfig struct {
	Enabled bool   `yaml:"enabled"`
	Address string `yaml:"address"` // e.g. 127.0.0.1:8899
}

// Config is the top-level configuration.
type Config struct {
	Browser BrowserConfig `yaml:"browser"`
	API     APIConfig     `yaml:"api"`
	Debug   bool          `yaml:"debug"`
}

// Default returns a Config with sensible defaults.
func Default() *Config {
	return &Config{
		Browser: BrowserConfig{
			Type:       "auto",
			UserDataDir: "",
			Headless:   false,
			StartupURL: "https://music.163.com/st/webplayer",
		},
		API:   APIConfig{Enabled: true, Address: "127.0.0.1:8899"},
		Debug: false,
	}
}

// Paths returns the XDG-compliant config, data and cache directories.
func Paths() (configDir, dataDir, cacheDir string) {
	xdgConfig := os.Getenv("XDG_CONFIG_HOME")
	if xdgConfig == "" {
		xdgConfig = filepath.Join(home(), ".config")
	}
	xdgData := os.Getenv("XDG_DATA_HOME")
	if xdgData == "" {
		xdgData = filepath.Join(home(), ".local", "share")
	}
	xdgCache := os.Getenv("XDG_CACHE_HOME")
	if xdgCache == "" {
		xdgCache = filepath.Join(home(), ".cache")
	}
	return filepath.Join(xdgConfig, "netease"),
		filepath.Join(xdgData, "netease"),
		filepath.Join(xdgCache, "netease")
}

// Load reads the config file at path (or the default XDG location when empty).
// A missing file falls back to defaults.
func Load(path string) (*Config, error) {
	cfg := Default()
	if path == "" {
		configDir, _, _ := Paths()
		path = filepath.Join(configDir, "config.yaml")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	return cfg, nil
}

func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

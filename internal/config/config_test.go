package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestPathsArePlatformNative checks the directories come from the OS helpers
// and are stable/non-empty on every platform.
func TestPathsArePlatformNative(t *testing.T) {
	cfgDir, dataDir, cacheDir := Paths()
	for _, d := range []string{cfgDir, dataDir, cacheDir} {
		if d == "" || !filepath.IsAbs(d) {
			t.Errorf("path %q is not absolute", d)
		}
	}
	if filepath.Base(cfgDir) != "netease" {
		t.Errorf("config dir = %q", cfgDir)
	}
	if root, err := os.UserConfigDir(); err == nil && runtime.GOOS != "windows" {
		if want := filepath.Join(root, "netease"); cfgDir != want {
			t.Errorf("config dir = %q, want %q", cfgDir, want)
		}
	}
}

// TestLoadFileDefaults makes sure a missing file yields defaults plus an empty
// path, which is how the app detects the first-run case.
func TestLoadFileDefaults(t *testing.T) {
	cfg, path, err := LoadFile(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if path != "" {
		t.Errorf("path = %q, want empty for a missing file", path)
	}
	if cfg.Backend.Level != "standard" || cfg.Backend.Player != "auto" || !cfg.Backend.Prefetch {
		t.Errorf("unexpected defaults: %+v", cfg.Backend)
	}
	if !cfg.API.Enabled {
		t.Errorf("API should be enabled by default: %+v", cfg.API)
	}
}

func TestLoadFileParses(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.yaml")
	body := "backend:\n  level: exhigh\n  player: ffplay\n  prefetch: false\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, path, err := LoadFile(p)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if path != p {
		t.Errorf("path = %q, want %q", path, p)
	}
	if cfg.Backend.Level != "exhigh" || cfg.Backend.Player != "ffplay" || cfg.Backend.Prefetch {
		t.Errorf("parsed config wrong: %+v", cfg.Backend)
	}
	// Fields not present in the file keep their defaults.
	if !cfg.API.Enabled || cfg.API.Address != "127.0.0.1:8899" {
		t.Errorf("unset fields should keep their defaults: %+v", cfg.API)
	}
}

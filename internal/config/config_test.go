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
	if cfg.Backend.Mode != "auto" || cfg.Backend.Player != "auto" || !cfg.Backend.Prefetch {
		t.Errorf("unexpected defaults: %+v", cfg.Backend)
	}
}

func TestLoadFileParses(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.yaml")
	body := "backend:\n  mode: api\n  base_url: \"http://10.0.0.5:3000\"\n  player: ffplay\n  prefetch: false\n"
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
	if cfg.Backend.Mode != "api" || cfg.Backend.Player != "ffplay" || cfg.Backend.Prefetch {
		t.Errorf("parsed config wrong: %+v", cfg.Backend)
	}
	if cfg.Backend.Level != "standard" {
		t.Errorf("unset field should keep its default, got %q", cfg.Backend.Level)
	}
}

// TestResolveMode covers the auto-detection matrix that makes a downloaded
// release work on machines with different tooling.
func TestResolveMode(t *testing.T) {
	cases := []struct {
		name                        string
		configured                  string
		hasBrowser, hasPlayer, serv bool
		want                        string
	}{
		{"explicit api wins", "api", true, true, true, "api"},
		{"explicit browser wins", "browser", true, true, true, "browser"},
		{"auto prefers api when ready", "auto", true, true, true, "api"},
		{"auto api needs a player", "auto", true, false, true, "browser"},
		{"auto api needs a server", "auto", true, true, false, "browser"},
		{"auto browser only", "", false, false, false, ""},
		{"auto chrome only", "", true, false, false, "browser"},
		{"auto player only falls back to api", "", false, true, false, "api"},
	}
	for _, c := range cases {
		cfg := Default()
		cfg.Backend.Mode = c.configured
		if got := cfg.ResolveMode(c.hasBrowser, c.hasPlayer, c.serv); got != c.want {
			t.Errorf("%s: ResolveMode(%v,%v,%v) = %q, want %q",
				c.name, c.hasBrowser, c.hasPlayer, c.serv, got, c.want)
		}
	}
}

func TestValidMode(t *testing.T) {
	for _, m := range []string{"", "auto", "api", "browser", "API", "Auto"} {
		if !ValidMode(m) {
			t.Errorf("ValidMode(%q) = false", m)
		}
	}
	// User-facing aliases: "http"/"web" mean browser mode.
	for _, m := range []string{"http", "web", "WEB"} {
		if got := NormalizeMode(m); got != "browser" {
			t.Errorf("NormalizeMode(%q) = %q, want browser", m, got)
		}
	}
	for _, m := range []string{"flac", "nope"} {
		if ValidMode(m) {
			t.Errorf("ValidMode(%q) = true", m)
		}
	}
}

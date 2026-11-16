package browser

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ErrNotFound reports that no supported (Chromium-based) browser is installed.
// Firefox cannot be driven over CDP, hence API mode is the way to run without
// Chrome.
var ErrNotFound = errors.New("no Chromium-based browser found " +
	"(install Chrome, Chromium, Edge or Brave, set browser.executable_path, " +
	"or use backend.mode: api with a native player such as mpv/ffplay)")

// candidate describes a supported browser family: bins are looked up on PATH,
// paths are absolute install locations that PATH misses (GUI app bundles).
type candidate struct {
	kind  Kind
	name  string
	bins  []string
	paths []string
}

var candidates = []candidate{
	{
		KindChrome, "Google Chrome",
		[]string{"google-chrome", "google-chrome-stable", "chrome"},
		[]string{
			`C:\Program Files\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		},
	},
	{
		KindChromium, "Chromium",
		[]string{"chromium", "chromium-browser"},
		[]string{
			`C:\Program Files\Chromium\Application\chrome.exe`,
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/snap/bin/chromium",
		},
	},
	{
		KindEdge, "Microsoft Edge",
		[]string{"microsoft-edge", "microsoft-edge-stable", "msedge"},
		[]string{
			`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
			`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		},
	},
	{
		KindBrave, "Brave",
		[]string{"brave-browser", "brave"},
		[]string{
			`C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`,
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		},
	},
}

// Resolve finds a browser binary. preferred may be "auto" or a Kind string;
// explicitPath, when non-empty, overrides all detection.
func Resolve(preferred, explicitPath string) (*Info, error) {
	if explicitPath != "" {
		return &Info{Kind: guessKind(explicitPath), Path: explicitPath, Name: "custom"}, nil
	}

	preferred = strings.ToLower(strings.TrimSpace(preferred))
	if preferred != "" && preferred != "auto" {
		if preferred == "firefox" {
			return nil, fmt.Errorf("Firefox cannot be automated over CDP: use backend.mode: api " +
				"with a native player (mpv/ffplay), or install Chrome/Chromium/Edge/Brave")
		}
		for _, c := range candidates {
			if string(c.kind) == preferred {
				if p := firstExisting(c); p != "" {
					return &Info{Kind: c.kind, Path: p, Name: c.name}, nil
				}
				return nil, fmt.Errorf("preferred browser %q not found; install it or set browser.executable_path", preferred)
			}
		}
		return nil, fmt.Errorf("unknown browser type %q (want auto|chrome|chromium|edge|brave)", preferred)
	}

	for _, c := range candidates {
		if p := firstExisting(c); p != "" {
			return &Info{Kind: c.kind, Path: p, Name: c.name}, nil
		}
	}
	return nil, ErrNotFound
}

// firstExisting returns the first usable binary for a candidate, skipping
// paths that belong to a different OS (the lists carry every platform).
func firstExisting(c candidate) string {
	for _, b := range c.bins {
		if p, err := exec.LookPath(b); err == nil && p != "" {
			return p
		}
	}
	for _, p := range c.paths {
		windowsPath := strings.HasPrefix(p, `C:\`) || strings.Contains(p, `\Program Files`)
		if (runtime.GOOS == "windows") != windowsPath {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func guessKind(path string) Kind {
	p := strings.ToLower(path)
	switch {
	case strings.Contains(p, "edge"):
		return KindEdge
	case strings.Contains(p, "brave"):
		return KindBrave
	case strings.Contains(p, "chromium"):
		return KindChromium
	default:
		return KindChrome
	}
}

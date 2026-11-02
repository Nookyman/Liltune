package browser

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// candidate describes a supported browser family: bins are looked up on PATH,
// and paths are checked as absolute install locations (mainly Windows).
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
		},
	},
	{
		KindChromium, "Chromium",
		[]string{"chromium", "chromium-browser"},
		[]string{
			`C:\Program Files\Chromium\Application\chrome.exe`,
		},
	},
	{
		KindEdge, "Microsoft Edge",
		[]string{"microsoft-edge", "microsoft-edge-stable", "msedge"},
		[]string{
			`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
			`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		},
	},
}

// Resolve finds a browser binary. preferred may be "auto" or a Kind string;
// explicitPath, when non-empty, overrides all detection.
func Resolve(preferred, explicitPath string) (*Info, error) {
	if explicitPath != "" {
		return &Info{Kind: guessKind(explicitPath), Path: explicitPath, Name: "custom"}, nil
	}

	if preferred != "" && preferred != "auto" {
		for _, c := range candidates {
			if string(c.kind) == preferred {
				if p := firstExisting(c); p != "" {
					return &Info{Kind: c.kind, Path: p, Name: c.name}, nil
				}
				return nil, fmt.Errorf("preferred browser %q not found; install it or set browser.executable_path", preferred)
			}
		}
		return nil, fmt.Errorf("unknown browser type %q (want auto|chrome|chromium|edge)", preferred)
	}

	for _, c := range candidates {
		if p := firstExisting(c); p != "" {
			return &Info{Kind: c.kind, Path: p, Name: c.name}, nil
		}
	}
	return nil, fmt.Errorf("no supported browser found; install Google Chrome (recommended) or set browser.executable_path")
}

func firstExisting(c candidate) string {
	for _, b := range c.bins {
		if p, err := exec.LookPath(b); err == nil && p != "" {
			return p
		}
	}
	for _, p := range c.paths {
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
	case strings.Contains(p, "chromium"):
		return KindChromium
	default:
		return KindChrome
	}
}

package audio

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Options selects and configures a native player.
type Options struct {
	// Player is "auto" (default), "mpv", "ffplay" or "browser". "browser"
	// returns ErrNoPlayer so the caller keeps the browser audio sink.
	Player string
	// Path overrides the detected player binary.
	Path string
	// Args are extra player arguments, e.g. []string{"--ao=alsa"} for mpv.
	Args []string
}

// Resolve finds a native player according to opts.
func Resolve(opts Options) (Player, error) {
	switch strings.ToLower(strings.TrimSpace(opts.Player)) {
	case "browser", "chrome", "none", "off", "disabled":
		return nil, ErrNoPlayer
	}

	if opts.Path != "" {
		base := strings.ToLower(filepath.Base(opts.Path))
		if strings.Contains(base, "mpv") {
			return newMpvPlayer(opts.Path, opts.Args), nil
		}
		return newFFplayPlayer(opts.Path, findProbe(), opts.Args), nil
	}

	prefer := strings.ToLower(strings.TrimSpace(opts.Player))
	wantMpv := prefer == "mpv" || prefer == "" || prefer == "auto"
	wantFFplay := prefer == "ffplay" || prefer == "" || prefer == "auto"

	if wantMpv {
		if p := findBinary("mpv"); p != "" {
			return newMpvPlayer(p, opts.Args), nil
		}
	}
	if wantFFplay {
		if p := findBinary("ffplay"); p != "" {
			return newFFplayPlayer(p, findProbe(), opts.Args), nil
		}
	}
	return nil, ErrNoPlayer
}

// Available lists the native players installed on this machine.
func Available() []string {
	var out []string
	for _, name := range []string{"mpv", "ffplay"} {
		if findBinary(name) != "" {
			out = append(out, name)
		}
	}
	return out
}

func findProbe() string { return findBinary("ffprobe") }

// findBinary looks a binary up in order: next to the running executable (a
// vendored/portable player shipped alongside liltune), then on PATH, then in the
// usual install locations for this OS (package managers, app bundles, per-user
// installs).
func findBinary(name string) string {
	names := []string{name}
	if runtime.GOOS == "windows" {
		names = append(names, name+".exe")
	}

	// 1) Beside the executable: lets a release ship `liltune` and `ffplay` (or
	//    `mpv`) in the same folder, so no system install is required.
	if dir := execDir(); dir != "" {
		for _, n := range names {
			p := filepath.Join(dir, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}

	// 2) Vendored in the repository's third_party tree (checked in so a clone
	//    works without installing anything).
	for _, dir := range vendorDirs() {
		for _, n := range names {
			p := filepath.Join(dir, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}

	// 3) On PATH.
	if p, err := exec.LookPath(name); err == nil && p != "" {
		return p
	}

	// 4) Usual install locations.
	for _, dir := range extraDirs() {
		for _, n := range names {
			p := filepath.Join(dir, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

// execDir is the directory of the running executable ("" when unavailable, e.g.
// under `go run` it points at a temp build dir that we still honour).
func execDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

// vendorDirs returns the vendored-player directories that may live inside the
// repository tree: third_party/ffplay/<os>-<arch>/ next to the executable or one
// level up (when the executable is in bin/).
func vendorDirs() []string {
	dir := execDir()
	if dir == "" {
		return nil
	}
	rel := filepath.Join("third_party", "ffplay", runtime.GOOS+"-"+runtime.GOARCH)
	return []string{
		filepath.Join(dir, rel),
		filepath.Join(filepath.Dir(dir), rel),
	}
}

// extraDirs lists OS-specific install locations that are often missing from a
// terminal's PATH (GUI app bundles, package-manager shims, per-user installs).
func extraDirs() []string {
	home, _ := os.UserHomeDir()
	var candidates []string

	switch runtime.GOOS {
	case "windows":
		candidates = []string{
			filepath.Join(os.Getenv("ProgramFiles"), "MPV Player"), // shinchiro.mpv (winget)
			filepath.Join(os.Getenv("ProgramFiles"), "mpv"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "mpv"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "mpv"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links"),
			filepath.Join(home, "scoop", "shims"),
			filepath.Join(os.Getenv("ProgramData"), "chocolatey", "bin"),
			filepath.Join(os.Getenv("ProgramFiles"), "ffmpeg", "bin"),
		}
	case "darwin":
		candidates = []string{
			"/opt/homebrew/bin",
			"/usr/local/bin",
			"/opt/local/bin",
			"/Applications/mpv.app/Contents/MacOS",
			filepath.Join(home, ".local", "bin"),
		}
	default:
		candidates = []string{
			"/usr/local/bin",
			"/usr/bin",
			"/bin",
			"/snap/bin",
			"/var/lib/flatpak/exports/bin",
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, "bin"),
		}
	}

	out := make([]string, 0, len(candidates))
	for _, d := range candidates {
		if d != "" && d != "." && d != string(filepath.Separator) {
			out = append(out, d)
		}
	}
	return out
}

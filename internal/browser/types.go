// Package browser finds a Chromium-family browser and drives it over CDP for
// one purpose only: showing the NetEase login page and reading back the session
// cookie. Playback does not involve a browser.
package browser

// Kind identifies a supported browser family.
type Kind string

const (
	KindChrome   Kind = "chrome"
	KindChromium Kind = "chromium"
	KindEdge     Kind = "edge"
	KindBrave    Kind = "brave"
)

// Info describes a resolved browser binary.
type Info struct {
	Kind Kind
	Path string
	Name string
}

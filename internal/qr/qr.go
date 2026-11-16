// Package qr renders QR codes as compact terminal text (half-block glyphs),
// shared by the browser backend (weapi QR login) and the API backend
// (NetEaseCloudMusicApi /login/qr/* login).
package qr

import (
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// LoginURL is the URL encoded in a login QR code for a given unikey.
func LoginURL(unikey string) string {
	return "https://music.163.com/login?codekey=" + unikey
}

// Encode renders text as a terminal QR code with a generous quiet zone.
func Encode(text string) (string, error) {
	out, _, err := Fit(text, 0, 0)
	return out, err
}

// Fit renders text as a terminal QR code that fits inside maxCols columns and
// maxRows lines (0 means "no limit"). It shrinks the quiet zone from 4 to 0
// modules until the code fits, which is what keeps the code inside a terminal
// pane of almost any size.
//
// ok is false when even a borderless code is too large for the given area; the
// caller should then ask for more space instead of drawing a broken
// (unscannable) code.
func Fit(text string, maxCols, maxRows int) (out string, ok bool, err error) {
	q, err := qrcode.New(text, qrcode.Low)
	if err != nil {
		return "", false, err
	}
	// The quiet zone is drawn by render() so its size can vary.
	q.DisableBorder = true
	bm := q.Bitmap()

	for _, border := range []int{4, 3, 2, 1, 0} {
		s, w, h := render(bm, border)
		if maxCols > 0 && w > maxCols {
			continue
		}
		if maxRows > 0 && h > maxRows {
			continue
		}
		return s, true, nil
	}
	// Nothing fits; hand back the borderless code so the caller can report how
	// much room is needed.
	s, _, _ := render(bm, 0)
	return s, false, nil
}

// Size reports the rendered column/line counts for text at the smallest quiet
// zone (0) and at the largest (4). Callers use it to tell the user how much
// space a code needs.
func Size(text string) (minCols, minRows, maxCols, maxRows int, err error) {
	q, err := qrcode.New(text, qrcode.Low)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	q.DisableBorder = true
	bm := q.Bitmap()
	_, minCols, minRows = render(bm, 0)
	_, maxCols, maxRows = render(bm, 4)
	return minCols, minRows, maxCols, maxRows, nil
}

// render draws the module grid with a quiet zone of border modules around it.
// One text column holds one module and one text line holds two modules, so the
// code stays roughly square in a character cell that is twice as tall as wide.
func render(bm [][]bool, border int) (string, int, int) {
	size := len(bm) + 2*border
	var b strings.Builder
	for y := 0; y < size; y += 2 {
		for x := 0; x < size; x++ {
			top := moduleAt(bm, x-border, y-border)
			bottom := moduleAt(bm, x-border, y+1-border)
			switch {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		b.WriteString("\n")
	}
	return b.String(), size, (size + 1) / 2
}

// moduleAt reads a module, treating positions outside the bitmap (the quiet
// zone) as light.
func moduleAt(bm [][]bool, x, y int) bool {
	if y < 0 || y >= len(bm) || x < 0 || x >= len(bm[y]) {
		return false
	}
	return bm[y][x]
}

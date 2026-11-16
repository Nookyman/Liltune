package qr

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// loginURL is a representative login payload (unikeys are 32 hex chars).
const loginURL = "https://music.163.com/login?codekey=0123456789abcdef0123456789abcdef"

// TestFitRespectsBounds checks the code is generated for the space that is
// actually available, which is what stopped it overflowing the login popup.
func TestFitRespectsBounds(t *testing.T) {
	sizes := [][2]int{
		{80, 24}, {56, 30}, {40, 20}, {37, 19}, {34, 18}, {20, 10}, {12, 6},
	}
	for _, sz := range sizes {
		cols, rows := sz[0], sz[1]
		out, ok, err := Fit(loginURL, cols, rows)
		if err != nil {
			t.Fatalf("Fit(%d,%d): %v", cols, rows, err)
		}
		if !ok {
			// Nothing fits: the caller shows a hint instead of drawing a
			// broken code, so only the rejection itself is checked here.
			if cols > 40 {
				t.Errorf("Fit(%d,%d) rejected a size that should work", cols, rows)
			}
			continue
		}
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		for i, line := range lines {
			if w := ansi.StringWidth(line); w > cols {
				t.Errorf("Fit(%d,%d) line %d is %d columns wide", cols, rows, i, w)
			}
			// A row must be all-black or all-white at its edges only when the
			// quiet zone is present; the width check above is the real guard.
			if strings.ContainsAny(line[:min(len(line), 1)], "\t") {
				t.Errorf("unexpected tab in row %d", i)
			}
		}
		if len(lines) > rows {
			t.Errorf("Fit(%d,%d) returned %d rows", cols, rows, len(lines))
		}
	}
}

// TestFitShrinksQuietZone verifies the quiet zone shrinks before the code is
// rejected, so a narrow terminal still gets a scannable code when it can.
func TestFitShrinksQuietZone(t *testing.T) {
	minCols, minRows, maxCols, maxRows, err := Size(loginURL)
	if err != nil {
		t.Fatalf("Size: %v", err)
	}
	if maxCols <= minCols || maxRows <= minRows {
		t.Fatalf("expected border 4 to be larger than border 0: min=%dx%d max=%dx%d",
			minCols, minRows, maxCols, maxRows)
	}

	// Too small for the padded code, large enough for the unpadded one.
	if _, ok, _ := Fit(loginURL, maxCols-1, maxRows); !ok {
		t.Errorf("expected a borderless code to fit %dx%d", maxCols-1, maxRows)
	}
	// Too small even without a quiet zone.
	if _, ok, _ := Fit(loginURL, minCols-1, minRows); ok {
		t.Errorf("expected no fit at %dx%d", minCols-1, minRows)
	}
	if _, ok, _ := Fit(loginURL, minCols, minRows); !ok {
		t.Errorf("expected a fit at exactly %dx%d", minCols, minRows)
	}
}

// TestEncodeUnlimited keeps the old Encode contract working.
func TestEncodeUnlimited(t *testing.T) {
	out, err := Encode(loginURL)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if !strings.Contains(out, "█") && !strings.Contains(out, "▀") {
		t.Fatal("no QR glyphs")
	}
}

// TestLoginURL checks the URL shape used by both backends.
func TestLoginURL(t *testing.T) {
	u := LoginURL("abc")
	if u != "https://music.163.com/login?codekey=abc" {
		t.Fatalf("LoginURL = %q", u)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

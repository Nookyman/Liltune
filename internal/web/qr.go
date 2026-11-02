package web

import (
	"context"
	"fmt"
	"strings"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	qrcode "github.com/skip2/go-qrcode"
)

// LoginQR fetches a fresh login unikey and renders the QR code as terminal
// text. It stores the unikey so PollQRLogin can check the scan status.
func (c *Controller) LoginQR() (string, error) {
	unikey, err := c.qrUnikey()
	if err != nil {
		return "", err
	}
	c.qrKey = unikey

	qr, err := qrcode.New("https://music.163.com/login?codekey="+unikey, qrcode.Low)
	if err != nil {
		return "", err
	}
	return renderQRBitmap(qr.Bitmap()), nil
}

// ensureCSRF caches the __csrf cookie from the browser, which the weapi login
// endpoints require. Best-effort: a missing token is not fatal.
func (c *Controller) ensureCSRF() {
	if c.csrfToken != "" {
		return
	}
	var cookies []*network.Cookie
	if err := c.run(chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		cookies, err = network.GetCookies().WithUrls([]string{"https://music.163.com/"}).Do(ctx)
		return err
	})); err != nil {
		return
	}
	for _, ck := range cookies {
		if ck.Name == "__csrf" && ck.Value != "" {
			c.csrfToken = ck.Value
			return
		}
	}
}

func (c *Controller) qrUnikey() (string, error) {
	c.ensureCSRF()
	out, _, err := c.weapiPost("/weapi/login/qrcode/unikey", map[string]any{"type": 1})
	if err != nil {
		return "", fmt.Errorf("qr unikey request: %w", err)
	}
	unikey, _ := out["unikey"].(string)
	if unikey == "" {
		return "", fmt.Errorf("empty qr unikey (resp=%v)", out)
	}
	return unikey, nil
}

// PollQRLogin polls the QR check endpoint once via weapi. It returns "waiting",
// "scanned", "expired" or "success". On success it installs the login cookie
// into the browser so playback works, and clears the pending unikey.
func (c *Controller) PollQRLogin() (string, error) {
	if c.qrKey == "" {
		return "", fmt.Errorf("no pending QR login")
	}
	c.ensureCSRF()
	out, cookies, err := c.weapiPost("/weapi/login/qrcode/client/login", map[string]any{"key": c.qrKey, "type": 1})
	if err != nil {
		return "", err
	}

	code := 0
	switch v := out["code"].(type) {
	case float64:
		code = int(v)
	case int:
		code = v
	}

	// The login cookie arrives either via Set-Cookie headers or in the body.
	musicU := ""
	for _, ck := range cookies {
		if ck.Name == "MUSIC_U" && ck.Value != "" {
			musicU = ck.Value
		}
	}
	if musicU == "" {
		if ckStr, ok := out["cookie"].(string); ok {
			for _, part := range strings.Split(ckStr, ";") {
				part = strings.TrimSpace(part)
				if strings.HasPrefix(part, "MUSIC_U=") {
					musicU = strings.TrimPrefix(part, "MUSIC_U=")
				}
			}
		}
	}

	switch code {
	case 800:
		c.qrKey = ""
		return "expired", nil
	case 801:
		return "waiting", nil
	case 802:
		return "scanned", nil
	case 803:
		if musicU != "" {
			if err := c.setBrowserCookie("MUSIC_U", musicU); err != nil {
				return "", err
			}
		}
		c.qrKey = ""
		return "success", nil
	default:
		return "", fmt.Errorf("qr check returned code %d (%v)", code, out["message"])
	}
}

// setBrowserCookie installs a cookie into the browser session.
func (c *Controller) setBrowserCookie(name, value string) error {
	return c.run(chromedp.ActionFunc(func(ctx context.Context) error {
		return network.SetCookie(name, value).
			WithDomain(".music.163.com").
			WithPath("/").
			Do(ctx)
	}))
}

// ReloadHome navigates the browser back to the home page (used after a QR login
// so the page reflects the logged-in state).
func (c *Controller) ReloadHome() error {
	return c.navigate("https://music.163.com/")
}

// renderQRBitmap renders a QR bitmap as compact terminal text: one module per
// column and two modules per line, using half-block characters (█▀▄) so the
// code stays roughly square while taking a fraction of the space.
func renderQRBitmap(bm [][]bool) string {
	var b strings.Builder
	for y := 0; y < len(bm); y += 2 {
		for x := range bm[y] {
			top := bm[y][x]
			bottom := y+1 < len(bm) && bm[y+1][x]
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
	return b.String()
}

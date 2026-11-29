package browser

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// loginPageURL is where the browser login starts: the page offers the QR code
// (NetEase app or WeChat), phone and e-mail tabs alike.
const loginPageURL = "https://music.163.com/#/login"

// Login opens a visible browser window at the NetEase login page and blocks
// until the user signs in there (or the timeout elapses), returning the session
// cookie string ("MUSIC_U=...; __csrf=...").
func Login(ctx context.Context, mgr *Manager, timeout time.Duration) (string, error) {
	if mgr.Info() == nil {
		return "", ErrNotFound
	}
	if mgr.Context() == nil {
		if _, err := mgr.Start(ctx); err != nil {
			return "", fmt.Errorf("启动浏览器失败: %w", err)
		}
	}
	if err := mgr.Navigate(loginPageURL); err != nil {
		return "", fmt.Errorf("打开登录页失败: %w", err)
	}

	deadline := time.Now().Add(timeout)
	for {
		if cookie := sessionCookie(mgr); cookie != "" {
			return cookie, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("等待登录超时（%.0f 秒）：请在浏览器窗口里完成登录", timeout.Seconds())
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// sessionCookie reads the login cookie (MUSIC_U + __csrf) from the browser.
func sessionCookie(mgr *Manager) string {
	cookies, err := mgr.Cookies("https://music.163.com/")
	if err != nil {
		return ""
	}
	var parts []string
	for _, ck := range cookies {
		if (ck.Name == "MUSIC_U" || ck.Name == "__csrf") && ck.Value != "" {
			parts = append(parts, ck.Name+"="+ck.Value)
		}
	}
	if len(parts) == 0 || !strings.Contains(strings.Join(parts, ";"), "MUSIC_U=") {
		return ""
	}
	return strings.Join(parts, "; ")
}

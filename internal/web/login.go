package web

import (
	"fmt"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/chromedp"
)

// LoginPassword signs in with account + password through the URS login iframe.
func (c *Controller) LoginPassword(account, password string) error {
	if err := c.navigate("https://music.163.com/#/login"); err != nil {
		return err
	}
	if err := c.wait(2 * time.Second); err != nil {
		return err
	}

	// The password form lives in an iframe whose id starts with "x-URS-iframe".
	var frames []*cdp.Node
	if err := c.run(chromedp.Nodes(`iframe[id^="x-URS-iframe"]`, &frames, chromedp.ByQuery)); err != nil {
		return err
	}
	if len(frames) == 0 {
		return fmt.Errorf("login iframe not found; make sure the login page has loaded")
	}
	frame := frames[0]

	accountSel := `input[name="email"], input[name="phone"]`
	err := c.run(chromedp.Tasks{
		chromedp.WaitVisible(accountSel, chromedp.ByQuery, chromedp.FromNode(frame)),
		chromedp.SendKeys(accountSel, account, chromedp.ByQuery, chromedp.FromNode(frame)),
		chromedp.SendKeys(`input[name="password"]`, password, chromedp.ByQuery, chromedp.FromNode(frame)),
		chromedp.Click(`a#dologin`, chromedp.ByQuery, chromedp.FromNode(frame)),
	})
	if err != nil {
		return fmt.Errorf("submit login form: %w", err)
	}
	return nil
}

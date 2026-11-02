// Command debugdom: after 2nd search + 单曲 tab, dump play button contexts.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"

	"netease/internal/browser"
	"netease/internal/web"
)

func main() {
	info, err := browser.Resolve("auto", "")
	if err != nil {
		log.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".local", "share", "netease", "browser")

	mgr := browser.NewManager(info, false, dir, false)
	ctx, err := mgr.Start(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer mgr.Close()

	wc := web.NewController(mgr, false)
	wc.SetContext(ctx)

	s1, _ := wc.Search("晴天")
	wc.Play(s1[0])
	time.Sleep(5 * time.Second)

	_ = chromedp.Run(ctx, chromedp.Navigate("https://music.163.com/st/webplayer"))
	time.Sleep(4 * time.Second)
	_ = chromedp.Run(ctx, chromedp.Click(`input.cmd-input`, chromedp.ByQuery))
	time.Sleep(300 * time.Millisecond)
	_ = chromedp.Run(ctx, chromedp.Evaluate(`(function(){var el=document.querySelector('input.cmd-input');if(el)el.select();return true;})()`, nil))
	_ = chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		return input.InsertText("我的中國心 张明敏").Do(ctx)
	}))
	time.Sleep(300 * time.Millisecond)
	_ = chromedp.Run(ctx, chromedp.KeyEvent("\r"))
	time.Sleep(3 * time.Second)

	// check if 单曲 tab is selected
	var tabState string
	_ = chromedp.Run(ctx, chromedp.Evaluate(`JSON.stringify((function(){var tabs=document.querySelectorAll('[role="tab"]');var out=[];for(var i=0;i<tabs.length;i++){out.push({t:(tabs[i].innerText||'').trim(), sel:tabs[i].getAttribute('aria-selected')});}return out;})())`, &tabState))
	fmt.Println("tabs:", tabState)

	// click 单曲
	_ = chromedp.Run(ctx, chromedp.Evaluate(`(function(){var tabs=document.querySelectorAll('[role="tab"]');for(var i=0;i<tabs.length;i++){if((tabs[i].innerText||'').trim()==='单曲'){tabs[i].click();return;}}})()`, nil))
	time.Sleep(2 * time.Second)

	// dump play button parent text
	var out string
	_ = chromedp.Run(ctx, chromedp.Evaluate(`JSON.stringify((function(){var btns=document.querySelectorAll('button[title="播放"]');var out=[];for(var i=0;i<btns.length&&i<6;i++){var b=btns[i];var p=b;for(var j=0;j<4&&p;j++){p=p.parentElement;if(p&&p.innerText&&p.innerText.length>3&&p.innerText.length<80)break;}out.push(p?p.innerText.trim().substring(0,60):'');}return out;})())`, &out))
	fmt.Println("play btn contexts:", out)
}

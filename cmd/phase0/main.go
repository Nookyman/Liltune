// Command phase0: search 我的中国心 (VIP filtered) and play the first result.
package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"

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

	songs, err := wc.Search("我的中国心")
	if err != nil || len(songs) == 0 {
		log.Fatalf("search: %v n=%d", err, len(songs))
	}
	log.Printf("results (VIP filtered): %d songs", len(songs))
	for i := 0; i < 3 && i < len(songs); i++ {
		log.Printf("  [%d] %s - %s", i+1, songs[i].Name, songs[i].Artists)
	}

	log.Printf(">>> play: %s - %s", songs[0].Name, songs[0].Artists)
	if err := wc.Play(songs[0]); err != nil {
		log.Fatalf("play: %v", err)
	}
	time.Sleep(6 * time.Second)

	st, err := wc.Status()
	if err != nil {
		log.Fatalf("status: %v", err)
	}
	n := ""
	if st.Song != nil {
		n = st.Song.Name
	}
	log.Printf("status: playing=%v song=%q", st.Playing, n)
	if st.Playing && n != "" {
		log.Println("PASS")
	} else {
		log.Println("FAIL")
	}
}

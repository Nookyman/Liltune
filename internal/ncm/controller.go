package ncm

import (
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/chromedp"

	"netease/internal/audio"
	"netease/internal/browser"
	"netease/internal/model"
	"netease/internal/player"
	"netease/internal/qr"
)

const searchLimit = 30

// fetchTimeout bounds how long a track download may take before playback falls
// back to streaming the remote URL directly.
const fetchTimeout = 45 * time.Second

// Controller implements the API backend. Data (search, song URL, lyrics,
// login, like) comes from a NetEaseCloudMusicApi server.
//
// Audio output has two modes:
//   - native player (mpv/ffplay): the default. No browser is needed at all, so
//     the player works on machines that only have Firefox installed, and the
//     track plays from a local cache file at real-time speed.
//   - browser <audio> sink: the fallback when no native player is installed.
//     It drives a minimal <audio> element over CDP.
type Controller struct {
	mgr   *browser.Manager
	cli   *Client
	queue *player.Queue
	level string
	debug bool

	cookiePath string

	ctx context.Context

	// mu serializes chromedp runs AND guards the mutable fields below. Public
	// methods lock it once and call unexported helpers that assume it is held
	// (so no method ever re-acquires it and deadlocks).
	mu sync.Mutex

	searchKeyword string
	searchOffset  int
	searchTotal   int

	qrKey string

	accountName string
	currentSong *model.Song
	mode        model.Mode
	autoDoneID  string
	audioReady  bool
	audioDur    float64

	// audio and cache are optional: nil audio means "use the browser sink".
	audio    audio.Player
	cache    *audio.Cache
	prefetch bool
}

// NewController builds an API-backend Controller. cookiePath is where the
// login cookie is persisted across runs (empty disables persistence).
func NewController(mgr *browser.Manager, baseURL, level, cookiePath string, debug bool, queue *player.Queue) *Controller {
	if level == "" {
		level = "standard"
	}
	c := &Controller{
		mgr:        mgr,
		cli:        NewClient(baseURL),
		queue:      queue,
		level:      level,
		debug:      debug,
		cookiePath: cookiePath,
		mode:       model.ModeLoop,
	}
	c.loadCookie()
	return c
}

// ConfigureAudio installs a native audio player and track cache. Passing a nil
// player keeps playback on the browser <audio> sink.
func (c *Controller) ConfigureAudio(p audio.Player, cache *audio.Cache, prefetch bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.audio = p
	c.cache = cache
	c.prefetch = prefetch
}

// NeedsBrowser reports whether this backend drives a browser. With a native
// player installed the API backend needs no Chromium at all.
func (c *Controller) NeedsBrowser() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.audio == nil
}

// SetContext binds the chromedp context (after browser Start).
func (c *Controller) SetContext(ctx context.Context) { c.ctx = ctx }

// Close releases the native player.
func (c *Controller) Close() error {
	c.mu.Lock()
	p := c.audio
	c.mu.Unlock()
	if p != nil {
		return p.Close()
	}
	return nil
}

// ---------------------------------------------------------------------------
// Cookie persistence

func (c *Controller) loadCookie() {
	if c.cookiePath == "" {
		return
	}
	if b, err := os.ReadFile(c.cookiePath); err == nil {
		if ck := strings.TrimSpace(string(b)); ck != "" {
			c.cli.SetCookie(ck)
		}
	}
}

func (c *Controller) saveCookie(ck string) {
	if c.cookiePath == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(c.cookiePath), 0o755)
	_ = os.WriteFile(c.cookiePath, []byte(ck), 0o600)
}

// ---------------------------------------------------------------------------
// Search

type cloudSearchResp struct {
	Result struct {
		Songs []struct {
			ID      int    `json:"id"`
			Name    string `json:"name"`
			Artists []struct {
				Name string `json:"name"`
			} `json:"ar"`
			Album struct {
				Name string `json:"name"`
			} `json:"al"`
			Fee int `json:"fee"`
		} `json:"songs"`
		SongCount int `json:"songCount"`
	} `json:"result"`
}

// Search queries /cloudsearch for page 1 and returns the song list.
func (c *Controller) Search(keyword string) ([]model.Song, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.searchKeyword = keyword
	c.searchOffset = 0
	songs, total, err := c.search(keyword, 0)
	if err != nil {
		return nil, err
	}
	c.searchTotal = total
	return songs, nil
}

func (c *Controller) search(keyword string, offset int) ([]model.Song, int, error) {
	q := url.Values{
		"keywords": {keyword},
		"type":     {"1"},
		"limit":    {strconv.Itoa(searchLimit)},
		"offset":   {strconv.Itoa(offset)},
		"total":    {"true"},
	}
	body, err := c.cli.Get("/cloudsearch", q)
	if err != nil {
		return nil, 0, err
	}
	var resp cloudSearchResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, 0, fmt.Errorf("decode search: %w", err)
	}
	songs := make([]model.Song, 0, len(resp.Result.Songs))
	for _, s := range resp.Result.Songs {
		artists := make([]string, 0, len(s.Artists))
		for _, a := range s.Artists {
			if a.Name != "" {
				artists = append(artists, a.Name)
			}
		}
		songs = append(songs, model.Song{
			ID:      strconv.Itoa(s.ID),
			Name:    s.Name,
			Artists: strings.Join(artists, " / "),
			Album:   s.Album.Name,
			VIP:     s.Fee > 0,
		})
	}
	return songs, resp.Result.SongCount, nil
}

// SearchNext loads the next page of the last search.
func (c *Controller) SearchNext() ([]model.Song, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	offset := c.searchOffset + searchLimit
	if offset >= c.searchTotal {
		return nil, fmt.Errorf("already on the last page")
	}
	songs, _, err := c.search(c.searchKeyword, offset)
	if err != nil {
		return nil, err
	}
	c.searchOffset = offset
	return songs, nil
}

// SearchPrev loads the previous page of the last search.
func (c *Controller) SearchPrev() ([]model.Song, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	offset := c.searchOffset - searchLimit
	if offset < 0 {
		return nil, fmt.Errorf("already on the first page")
	}
	songs, _, err := c.search(c.searchKeyword, offset)
	if err != nil {
		return nil, err
	}
	c.searchOffset = offset
	return songs, nil
}

// SearchPageInfo returns the current page number (1-based) and total pages.
func (c *Controller) SearchPageInfo() (page, pages int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.searchTotal <= 0 {
		return 1, 1
	}
	page = c.searchOffset/searchLimit + 1
	pages = (c.searchTotal + searchLimit - 1) / searchLimit
	return page, pages
}

// ---------------------------------------------------------------------------
// Playback

// Play resolves the song URL, makes it available locally and starts playback.
// The network work happens outside the controller lock so status polling and
// lyric fetches keep flowing while a track downloads.
func (c *Controller) Play(song model.Song) error {
	if song.ID == "" {
		return fmt.Errorf("song has no id")
	}
	u, dur, err := c.resolve(song.ID)
	if err != nil {
		return err
	}
	if u == "" {
		if c.cli.Cookie() == "" {
			return fmt.Errorf("需要先登录：输入 /login（弹浏览器扫码）或 /login password")
		}
		return fmt.Errorf("%s - %s 拿不到可播放地址（无版权或需要会员）；可以换一首，或把 backend.level 调到 standard", song.Name, song.Artists)
	}
	src := c.prepare(song.ID, u)

	c.mu.Lock()
	defer c.mu.Unlock()
	c.currentSong = &song
	c.autoDoneID = ""
	c.audioDur = dur
	if c.audio != nil {
		if err := c.audio.Play(src, dur); err != nil {
			return err
		}
		if c.prefetch {
			go c.prefetchNext()
		}
		return nil
	}
	return c.loadAndPlay(src)
}

// resolve looks up the playable URL (with the unblock fallback) and the track
// duration. It deliberately takes no lock: these are plain HTTP reads (level is
// fixed at construction, the client is internally synchronized) and holding the
// controller lock through them would stall the 500ms status poll.
func (c *Controller) resolve(id string) (string, float64, error) {
	u, err := c.songURL(id)
	if err != nil {
		return "", 0, err
	}
	return u, c.durationOf(id), nil
}

// prepare returns a playable source: the cached local file when possible,
// otherwise the remote URL (so a slow or failing download never blocks play).
func (c *Controller) prepare(id, rawURL string) string {
	c.mu.Lock()
	cache := c.cache
	c.mu.Unlock()
	if cache == nil {
		return rawURL
	}
	if p, ok := cache.Lookup(id); ok {
		return p
	}
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	p, err := cache.Get(ctx, id, rawURL)
	if err != nil {
		if c.debug {
			fmt.Fprintf(os.Stderr, "audio: download %s failed, streaming: %v\n", id, err)
		}
		return rawURL
	}
	return p
}

// prefetchNext downloads the next track in the background so skipping ahead is
// instant and never stutters.
func (c *Controller) prefetchNext() {
	c.mu.Lock()
	n := c.queue.Length()
	cur := c.queue.CurrentIndex()
	mode := c.mode
	cache := c.cache
	c.mu.Unlock()
	if cache == nil || n == 0 {
		return
	}
	next := cur + 1
	switch mode {
	case model.ModeLoopOne:
		return // same track, already cached
	case model.ModeShuffle:
		if n > 1 {
			for next == cur {
				next = rand.Intn(n)
			}
		}
	case model.ModeLoop:
		next = (cur + 1) % n
	default:
		if next >= n {
			return
		}
	}
	song, ok := c.queue.SongAt(next + 1)
	if !ok || song.ID == "" {
		return
	}
	if _, hit := cache.Lookup(song.ID); hit {
		return
	}
	u, err := c.songURL(song.ID)
	if err != nil || u == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	_, _ = cache.Get(ctx, song.ID, u)
}

// durationOf reads the track length in seconds from /song/detail (0 when
// unknown; the player then falls back to its own probing).
func (c *Controller) durationOf(id string) float64 {
	body, err := c.cli.Get("/song/detail", url.Values{"ids": {"[" + id + "]"}})
	if err != nil {
		return 0
	}
	var resp struct {
		Songs []struct {
			DT int `json:"dt"`
		} `json:"songs"`
	}
	if json.Unmarshal(body, &resp) != nil || len(resp.Songs) == 0 {
		return 0
	}
	return float64(resp.Songs[0].DT) / 1000
}

// songURL resolves a playable URL, falling back to the unblock (解灰) source
// when the standard request returns nothing.
func (c *Controller) songURL(id string) (string, error) {
	u, err := c.songURLWith(id, false)
	if err == nil && u != "" {
		return u, nil
	}
	if err != nil {
		// fall through to the unblock attempt below
	}
	if u2, err2 := c.songURLWith(id, true); err2 == nil && u2 != "" {
		return u2, nil
	} else if err2 != nil {
		if err != nil {
			return "", err
		}
		return "", err2
	}
	return "", nil
}

func (c *Controller) songURLWith(id string, unblock bool) (string, error) {
	q := url.Values{
		"id":    {id},
		"level": {c.level},
	}
	if unblock {
		q.Set("unblock", "true")
	}
	body, err := c.cli.Get("/song/url/v1", q)
	if err != nil {
		return "", err
	}
	var resp struct {
		Data []struct {
			URL *string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", err
	}
	if len(resp.Data) > 0 && resp.Data[0].URL != nil && *resp.Data[0].URL != "" {
		return *resp.Data[0].URL, nil
	}
	return "", nil
}

// loadAndPlay loads the minimal audio page (once) and plays the URL in the
// browser sink. Only used when no native player is installed.
func (c *Controller) loadAndPlay(u string) error {
	if !c.audioReady {
		if err := c.navigate("about:blank"); err != nil {
			return err
		}
		c.audioReady = true
	}
	var ok bool
	if err := c.eval(`var a=document.getElementById('netease-audio'); if(!a){a=document.createElement('audio'); a.id='netease-audio'; a.preload='auto'; document.body.appendChild(a);} a.src=`+jsStr(u)+`; a.play(); return true;`, &ok); err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("failed to start audio playback")
	}
	return nil
}

// Pause pauses playback.
func (c *Controller) Pause() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.audio != nil {
		return c.audio.Pause()
	}
	return c.eval(`var a=document.getElementById('netease-audio'); if(a) a.pause(); return true;`, nil)
}

// Resume resumes playback.
func (c *Controller) Resume() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.audio != nil {
		return c.audio.Resume()
	}
	return c.eval(`var a=document.getElementById('netease-audio'); if(a) a.play(); return true;`, nil)
}

// Next advances to the next song according to the playback mode.
func (c *Controller) Next() error { return c.step(1) }

// Previous goes back to the previous song.
func (c *Controller) Previous() error { return c.step(-1) }

// step picks the next track under the lock, then plays it outside the lock so
// a download does not stall status polling.
func (c *Controller) step(delta int) error {
	c.mu.Lock()
	n := c.queue.Length()
	if n == 0 {
		c.mu.Unlock()
		return fmt.Errorf("queue is empty (search first)")
	}
	cur := c.queue.CurrentIndex() // 0-based, -1 if none

	var next int
	switch c.mode {
	case model.ModeLoopOne:
		next = cur
		if next < 0 {
			next = 0
		}
	case model.ModeShuffle:
		if n == 1 {
			next = 0
		} else {
			next = cur
			for next == cur {
				next = rand.Intn(n)
			}
		}
	case model.ModeLoop:
		next = (cur + delta + n) % n
	default: // sequential
		next = cur + delta
		if next < 0 {
			next = 0
		}
		if next >= n {
			c.mu.Unlock()
			return fmt.Errorf("end of queue (use /mode loop to wrap around)")
		}
	}

	song, ok := c.queue.SongAt(next + 1)
	if !ok {
		c.mu.Unlock()
		return fmt.Errorf("no song to play")
	}
	c.queue.SetCurrent(next + 1)
	c.mu.Unlock()
	return c.Play(song)
}

// SetMode stores the playback mode (no browser involvement in API mode).
func (c *Controller) SetMode(mode model.Mode) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mode = mode
	return nil
}

// Status reports the real playback state and auto-advances once when a song
// has ended.
func (c *Controller) Status() (model.Status, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.audio != nil {
		st, err := c.audio.Status()
		if err != nil {
			return model.Status{}, err
		}
		if st.Finished && c.currentSong != nil && c.autoDoneID != c.currentSong.ID {
			c.autoDoneID = c.currentSong.ID
			go c.Next()
		}
		dur := st.Duration
		if dur <= 0 {
			dur = c.audioDur
		}
		pos := st.Position
		if st.Finished && dur > 0 {
			pos = dur
		}
		return model.Status{
			Playing:  st.Playing,
			Song:     c.currentSong,
			Position: pos,
			Duration: dur,
			Mode:     c.mode,
		}, nil
	}

	var st struct {
		Playing  bool    `json:"playing"`
		Ended    bool    `json:"ended"`
		Position float64 `json:"position"`
		Duration float64 `json:"duration"`
	}
	err := c.eval(`var a=document.getElementById('netease-audio'); if(!a){return {playing:false,ended:false,position:0,duration:0};} return {playing:!a.paused&&!a.ended, ended:a.ended, position:a.currentTime, duration:a.duration||0};`, &st)
	if err != nil {
		return model.Status{}, err
	}

	if st.Ended && st.Duration > 0 && c.currentSong != nil && c.currentSong.ID != "" && c.autoDoneID != c.currentSong.ID {
		c.autoDoneID = c.currentSong.ID
		go c.Next()
	}

	return model.Status{
		Playing:  st.Playing,
		Song:     c.currentSong,
		Position: st.Position,
		Duration: st.Duration,
		Mode:     c.mode,
	}, nil
}

// ---------------------------------------------------------------------------
// Lyrics

// Lyrics fetches LRC lyrics from /lyric and parses them.
func (c *Controller) Lyrics(song model.Song) ([]model.LyricLine, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if song.ID == "" {
		return nil, fmt.Errorf("song has no id")
	}
	body, err := c.cli.Get("/lyric", url.Values{"id": {song.ID}})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Lrc struct {
			Lyric string `json:"lyric"`
		} `json:"lrc"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode lyric: %w", err)
	}
	if strings.TrimSpace(resp.Lrc.Lyric) == "" {
		return nil, fmt.Errorf("no lyrics found")
	}
	return model.ParseLRC(resp.Lrc.Lyric), nil
}

// ---------------------------------------------------------------------------
// Playlist / like

// AddToPlaylist likes the song (adds it to 我喜欢的音乐) via /like.
func (c *Controller) AddToPlaylist(song model.Song) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if song.ID == "" {
		return fmt.Errorf("song has no id")
	}
	if c.cli.Cookie() == "" {
		return fmt.Errorf("login required to like a song (/login first)")
	}
	body, err := c.cli.Get("/like", url.Values{"id": {song.ID}, "like": {"true"}})
	if err != nil {
		return err
	}
	var resp struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return err
	}
	if resp.Code != 200 {
		return fmt.Errorf("like failed (code %d)", resp.Code)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Login

// LoginQR fetches a login unikey and returns the URL to encode. The URL is
// built by the API server with platform=web, so it carries a chainId: scanning
// it with the NetEase app *or* with WeChat (which opens the page in its own
// browser, where any login method works) completes the same login. The TUI
// renders it at whatever size the terminal has (see internal/qr.Fit).
func (c *Controller) LoginQR() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// The API server hands out one unikey per anonymous session and keeps
	// returning it (even after it expired), so ask for a fresh session for
	// every attempt: otherwise the QR shows a dead key and scanning does
	// nothing.
	c.cli.SetSession("MUSIC_A=" + randomHex(64))

	body, err := c.cli.Get("/login/qr/key", nil)
	if err != nil {
		return "", err
	}
	var keyResp struct {
		Data struct {
			Unikey string `json:"unikey"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &keyResp); err != nil {
		return "", err
	}
	unikey := keyResp.Data.Unikey
	if unikey == "" {
		return "", fmt.Errorf("empty qr unikey (resp=%s)", string(body))
	}
	c.qrKey = unikey

	// Ask the server for the canonical login URL (adds chainId for web login).
	if body, err := c.cli.Get("/login/qr/create", url.Values{"key": {unikey}, "platform": {"web"}}); err == nil {
		var createResp struct {
			Data struct {
				QRURL string `json:"qrurl"`
			} `json:"data"`
		}
		if json.Unmarshal(body, &createResp) == nil && createResp.Data.QRURL != "" {
			return createResp.Data.QRURL, nil
		}
	}
	// Older API servers may not implement /login/qr/create.
	return qr.LoginURL(unikey), nil
}

// PollQRLogin polls /login/qr/check once. Returns "waiting", "scanned",
// "expired" or "success"; on success the login cookie is stored and persisted.
func (c *Controller) PollQRLogin() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.qrKey == "" {
		return "", fmt.Errorf("no pending QR login")
	}
	body, err := c.cli.Get("/login/qr/check", url.Values{"key": {c.qrKey}})
	if err != nil {
		return "", err
	}
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Cookie  string `json:"cookie"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", err
	}
	switch resp.Code {
	case 800:
		c.qrKey = ""
		c.cli.ClearSession()
		return "expired", nil
	case 801:
		return "waiting", nil
	case 802:
		return "scanned", nil
	case 803:
		c.qrKey = ""
		c.cli.ClearSession()
		if resp.Cookie == "" {
			return "", fmt.Errorf("扫码成功但接口没有返回登录 cookie（API 服务版本过旧？请更新 api-enhanced）")
		}
		c.cli.SetCookie(resp.Cookie)
		c.saveCookie(resp.Cookie)
		// Trust but verify: without a working MUSIC_U the app would look logged
		// in while every request stays anonymous.
		if ok, err := c.loggedInLocked(); err == nil && !ok {
			return "", fmt.Errorf("扫码成功但 cookie 未被网易云接受，请重试或改用 /login password")
		}
		return "success", nil
	default:
		return "", fmt.Errorf("qr check returned code %d (%s)", resp.Code, resp.Message)
	}
}

// LoginPassword signs in with phone + password or email + password.
func (c *Controller) LoginPassword(account, password string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var path string
	var q url.Values
	if isPhone(account) {
		path = "/login/cellphone"
		q = url.Values{"phone": {account}, "password": {password}}
	} else {
		path = "/login"
		q = url.Values{"email": {account}, "password": {password}}
	}
	body, err := c.cli.Get(path, q)
	if err != nil {
		return err
	}
	var resp struct {
		Code    int    `json:"code"`
		Cookie  string `json:"cookie"`
		Message string `json:"message"`
		Msg     string `json:"msg"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return err
	}
	if resp.Code != 200 {
		msg := resp.Message
		if msg == "" {
			msg = resp.Msg
		}
		if msg == "" {
			msg = "login failed"
		}
		return fmt.Errorf("login failed: %s", msg)
	}
	if resp.Cookie != "" {
		c.cli.SetCookie(resp.Cookie)
		c.saveCookie(resp.Cookie)
	}
	return nil
}

// IsLoggedIn reports whether the stored cookie corresponds to a logged-in
// account (via /login/status).
func (c *Controller) IsLoggedIn() (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loggedInLocked()
}

// loggedInLocked is IsLoggedIn without taking the lock.
func (c *Controller) loggedInLocked() (bool, error) {
	if c.cli.Cookie() == "" {
		return false, nil
	}
	body, err := c.cli.Get("/login/status", nil)
	if err != nil {
		return false, err
	}
	var resp struct {
		Data struct {
			Account json.RawMessage `json:"account"`
			Profile struct {
				Nickname string `json:"nickname"`
			} `json:"profile"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return false, err
	}
	acct := strings.TrimSpace(string(resp.Data.Account))
	ok := acct != "" && acct != "null"
	if !ok {
		c.accountName = ""
		return false, nil
	}
	c.accountName = resp.Data.Profile.Nickname
	return true, nil
}

// AccountName returns the display name of the logged-in user ("" when unknown).
func (c *Controller) AccountName() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.accountName
}

// ImportCookie adopts a session cookie obtained elsewhere (a browser login or a
// pasted MUSIC_U value), persists it and verifies it against /login/status.
func (c *Controller) ImportCookie(cookie string) error {
	cookie = strings.TrimSpace(cookie)
	if cookie == "" {
		return fmt.Errorf("empty cookie")
	}
	if !strings.Contains(cookie, "MUSIC_U=") && !strings.Contains(cookie, "MUSIC_A=") {
		return fmt.Errorf("cookie 里没有 MUSIC_U，复制浏览器里 music.163.com 的 MUSIC_U 值（形如 MUSIC_U=xxxx）")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	prev := c.cli.Cookie()
	c.cli.SetCookie(cookie)
	ok, err := c.loggedInLocked()
	if err != nil {
		c.cli.SetCookie(prev)
		return err
	}
	if !ok {
		c.cli.SetCookie(prev)
		return fmt.Errorf("cookie 无效或已过期（网易云未认可），请在浏览器里重新登录后复制")
	}
	c.saveCookie(cookie)
	return nil
}

// ReloadHome is a no-op in API mode (there is no NetEase page to reload).
func (c *Controller) ReloadHome() error { return nil }

// ---------------------------------------------------------------------------
// chromedp helpers (caller holds c.mu)

func (c *Controller) navigate(u string) error {
	if c.ctx == nil {
		return fmt.Errorf("browser not started")
	}
	return chromedp.Run(c.ctx, chromedp.Navigate(u))
}

func (c *Controller) eval(body string, out any) error {
	if out == nil {
		return chromedp.Run(c.ctx, chromedp.Evaluate(jsJSON(body), nil))
	}
	var raw string
	if err := chromedp.Run(c.ctx, chromedp.Evaluate(jsJSON(body), &raw)); err != nil {
		return err
	}
	if raw == "" || raw == "null" || raw == "undefined" {
		return fmt.Errorf("empty JS result")
	}
	return json.Unmarshal([]byte(raw), out)
}

func jsJSON(body string) string {
	return "JSON.stringify((function(){" + body + "})())"
}

func jsStr(s string) string {
	return strconv.Quote(s)
}

// randomHex returns n random bytes as hex, used for an anonymous session id.
func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := crand.Read(buf); err != nil {
		return fmt.Sprintf("%064x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func isPhone(s string) bool {
	s = strings.TrimPrefix(s, "+")
	if len(s) != 11 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return strings.HasPrefix(s, "1")
}

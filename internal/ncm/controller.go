package ncm

import (
	"context"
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

	"netease/internal/audio"
	"netease/internal/model"
	"netease/internal/player"
	"netease/internal/qr"
)

const searchLimit = 30

// fetchTimeout bounds how long a track download may take before playback falls
// back to streaming the remote URL directly.
const fetchTimeout = 45 * time.Second

// Controller is the music source and playback engine. It talks to music.163.com
// (via the Client) for search, song URLs, lyrics, login and likes, and outputs
// audio through a native player (mpv/ffplay). No browser is involved.
type Controller struct {
	cli   Client
	queue *player.Queue
	level string
	debug bool

	cookiePath string

	// mu guards the mutable fields below. Public methods lock it once and call
	// unexported helpers that assume it is held (so no method ever re-acquires it
	// and deadlocks). Network work (song URL, downloads) happens outside the lock
	// so the 500ms status poll keeps flowing.
	mu sync.Mutex

	searchKeyword string
	searchOffset  int
	searchTotal   int

	qrKey string // pending QR-login unikey

	accountName string
	currentSong *model.Song
	mode        model.Mode
	autoDoneID  string
	audioDur    float64

	audio    audio.Player
	cache    *audio.Cache
	prefetch bool
}

// NewController builds a Controller on the given music-source Client (normally
// a direct music.163.com client). cookiePath is where the login cookie is
// persisted across runs (empty disables persistence).
func NewController(level, cookiePath string, debug bool, queue *player.Queue, cli Client) *Controller {
	if level == "" {
		level = "standard"
	}
	c := &Controller{
		cli:        cli,
		queue:      queue,
		level:      level,
		debug:      debug,
		cookiePath: cookiePath,
		mode:       model.ModeLoop,
	}
	c.loadCookie()
	return c
}

// ConfigureAudio installs the native audio player and track cache.
func (c *Controller) ConfigureAudio(p audio.Player, cache *audio.Cache, prefetch bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.audio = p
	c.cache = cache
	c.prefetch = prefetch
}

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
			ID       int    `json:"id"`
			Name     string `json:"name"`
			Duration int    `json:"duration"` // milliseconds
			Artists  []struct {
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

// Search queries /cloudsearch for page 1 and returns the song list. The network
// call happens outside the lock so a slow search never stalls the status poll.
func (c *Controller) Search(keyword string) ([]model.Song, error) {
	songs, total, err := c.search(keyword, 0)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.searchKeyword = keyword
	c.searchOffset = 0
	c.searchTotal = total
	c.mu.Unlock()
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
			ID:       strconv.Itoa(s.ID),
			Name:     s.Name,
			Artists:  strings.Join(artists, " / "),
			Album:    s.Album.Name,
			VIP:      s.Fee > 0,
			Duration: float64(s.Duration) / 1000,
		})
	}
	return songs, resp.Result.SongCount, nil
}

// SearchNext loads the next page of the last search. The network call happens
// outside the lock so a slow page flip never stalls the status poll.
func (c *Controller) SearchNext() ([]model.Song, error) {
	c.mu.Lock()
	offset := c.searchOffset + searchLimit
	total := c.searchTotal
	keyword := c.searchKeyword
	c.mu.Unlock()
	if offset >= total {
		return nil, fmt.Errorf("already on the last page")
	}
	songs, _, err := c.search(keyword, offset)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.searchOffset = offset
	c.mu.Unlock()
	return songs, nil
}

// SearchPrev loads the previous page of the last search. The network call
// happens outside the lock so a slow page flip never stalls the status poll.
func (c *Controller) SearchPrev() ([]model.Song, error) {
	c.mu.Lock()
	offset := c.searchOffset - searchLimit
	keyword := c.searchKeyword
	c.mu.Unlock()
	if offset < 0 {
		return nil, fmt.Errorf("already on the first page")
	}
	songs, _, err := c.search(keyword, offset)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.searchOffset = offset
	c.mu.Unlock()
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
	u, dur, err := c.resolve(song.ID, song.Duration)
	if err != nil {
		return err
	}
	if u == "" {
		if c.cli.Cookie() == "" {
			return fmt.Errorf("需要先登录：输入 /login 扫码，或用 /login cookie MUSIC_U=... 粘贴登录态")
		}
		return fmt.Errorf("%s - %s 拿不到可播放地址（无版权或需要会员）；可以换一首，或把 level 调到 standard", song.Name, song.Artists)
	}
	src := c.prepare(song.ID, u)

	c.mu.Lock()
	defer c.mu.Unlock()
	c.currentSong = &song
	c.autoDoneID = ""
	c.audioDur = dur
	if c.audio == nil {
		return fmt.Errorf("未配置音频播放器：请安装 mpv（推荐）或 ffmpeg/ffplay 后重新启动")
	}
	if err := c.audio.Play(src, dur); err != nil {
		return err
	}
	if c.prefetch {
		go c.prefetchNext()
	}
	return nil
}

// resolve looks up the playable URL (with the unblock fallback) and the track
// duration. hintDur (from the search result, when available) avoids an extra
// /song/detail round-trip. It deliberately takes no lock: these are plain HTTP
// reads and holding the controller lock would stall the 500ms status poll.
func (c *Controller) resolve(id string, hintDur float64) (string, float64, error) {
	u, err := c.songURL(id)
	if err != nil {
		return "", 0, err
	}
	dur := hintDur
	if dur <= 0 {
		dur = c.durationOf(id)
	}
	return u, dur, nil
}

// prepare returns a playable source. A cached local file is used when available;
// otherwise the remote URL is returned immediately (streaming) and the track is
// downloaded into the cache in the background for the next play. This keeps song
// switching snappy instead of blocking on a download.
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
	// 未命中：后台下载，立即返回 URL 流式播放（mpv 的 --cache 会缓冲）。
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
		defer cancel()
		_, _ = cache.Get(ctx, id, rawURL)
	}()
	return rawURL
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
// and finally to the public 128k outer URL (the same trick musicbox uses), so a
// track that weapi cannot resolve still plays.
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
	// 兜底：公开 128k URL，无需登录也能播（musicbox 同款）。
	return fmt.Sprintf("http://music.163.com/song/media/outer/url?id=%s.mp3", id), nil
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

// Pause pauses playback.
func (c *Controller) Pause() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.audio == nil {
		return nil
	}
	return c.audio.Pause()
}

// Resume resumes playback.
func (c *Controller) Resume() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.audio == nil {
		return nil
	}
	return c.audio.Resume()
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

// SetMode stores the playback mode.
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

	if c.audio == nil {
		return model.Status{Playing: false, Song: c.currentSong, Mode: c.mode}, nil
	}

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

// ---------------------------------------------------------------------------
// Lyrics

// Lyrics fetches LRC lyrics from /lyric and parses them. When a translated
// track (tlyric) is present, its lines are merged under the original text.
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
		Tlyric struct {
			Lyric string `json:"lyric"`
		} `json:"tlyric"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode lyric: %w", err)
	}

	lines := model.ParseLRC(resp.Lrc.Lyric)
	if len(lines) == 0 {
		// No original lyrics: fall back to the translation only.
		lines = model.ParseLRC(resp.Tlyric.Lyric)
		if len(lines) == 0 {
			return nil, fmt.Errorf("no lyrics found")
		}
		return lines, nil
	}
	if strings.TrimSpace(resp.Tlyric.Lyric) != "" {
		lines = model.MergeTranslation(lines, resp.Tlyric.Lyric)
	}
	return lines, nil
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
// Playlists / recent

// uid returns the logged-in user id ("" when not logged in or unknown).
func (c *Controller) uid() string {
	body, err := c.cli.Get("/login/status", nil)
	if err != nil {
		return ""
	}
	var resp struct {
		Data struct {
			Account struct {
				ID int `json:"id"`
			} `json:"account"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &resp) != nil {
		return ""
	}
	return strconv.Itoa(resp.Data.Account.ID)
}

// Playlists returns the logged-in user's playlists (歌单).
func (c *Controller) Playlists() ([]model.Playlist, error) {
	uid := c.uid()
	if uid == "" {
		return nil, fmt.Errorf("需要先登录才能查看歌单")
	}
	body, err := c.cli.Get("/user/playlist", url.Values{"uid": {uid}})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Playlist []struct {
			ID         int    `json:"id"`
			Name       string `json:"name"`
			TrackCount int    `json:"trackCount"`
		} `json:"playlist"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode playlists: %w", err)
	}
	pls := make([]model.Playlist, 0, len(resp.Playlist))
	for _, p := range resp.Playlist {
		pls = append(pls, model.Playlist{
			ID:         strconv.Itoa(p.ID),
			Name:       p.Name,
			TrackCount: p.TrackCount,
		})
	}
	return pls, nil
}

// PlaylistSongs returns the songs in a playlist (歌单).
func (c *Controller) PlaylistSongs(id string) ([]model.Song, error) {
	body, err := c.cli.Get("/playlist/detail", url.Values{"id": {id}})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Playlist struct {
			Tracks []struct {
				ID   int    `json:"id"`
				Name string `json:"name"`
				Ar   []struct {
					Name string `json:"name"`
				} `json:"ar"`
				Al struct {
					Name string `json:"name"`
				} `json:"al"`
				Fee int `json:"fee"`
			} `json:"tracks"`
		} `json:"playlist"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode playlist detail: %w", err)
	}
	songs := make([]model.Song, 0, len(resp.Playlist.Tracks))
	for _, t := range resp.Playlist.Tracks {
		artists := make([]string, 0, len(t.Ar))
		for _, a := range t.Ar {
			if a.Name != "" {
				artists = append(artists, a.Name)
			}
		}
		songs = append(songs, model.Song{
			ID:      strconv.Itoa(t.ID),
			Name:    t.Name,
			Artists: strings.Join(artists, " / "),
			Album:   t.Al.Name,
			VIP:     t.Fee > 0,
		})
	}
	return songs, nil
}

// RecentSongs returns the user's recently played songs.
func (c *Controller) RecentSongs() ([]model.Song, error) {
	uid := c.uid()
	if uid == "" {
		return nil, fmt.Errorf("需要先登录才能查看最近播放")
	}
	body, err := c.cli.Get("/record/recent/song", url.Values{"uid": {uid}})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Data struct {
			List []struct {
				Data struct {
					ID   int    `json:"id"`
					Name string `json:"name"`
					Ar   []struct {
						Name string `json:"name"`
					} `json:"ar"`
					Al struct {
						Name string `json:"name"`
					} `json:"al"`
					Fee int `json:"fee"`
				} `json:"data"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode recent songs: %w", err)
	}
	songs := make([]model.Song, 0, len(resp.Data.List))
	for _, item := range resp.Data.List {
		d := item.Data
		artists := make([]string, 0, len(d.Ar))
		for _, a := range d.Ar {
			if a.Name != "" {
				artists = append(artists, a.Name)
			}
		}
		songs = append(songs, model.Song{
			ID:      strconv.Itoa(d.ID),
			Name:    d.Name,
			Artists: strings.Join(artists, " / "),
			Album:   d.Al.Name,
			VIP:     d.Fee > 0,
		})
	}
	return songs, nil
}

// AddSongToPlaylist adds a song to a specific playlist (歌单).
func (c *Controller) AddSongToPlaylist(songID, playlistID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if songID == "" || playlistID == "" {
		return fmt.Errorf("歌曲或歌单 id 为空")
	}
	if c.cli.Cookie() == "" {
		return fmt.Errorf("需要先登录才能加入歌单")
	}
	body, err := c.cli.Get("/playlist/tracks", url.Values{
		"op":     {"add"},
		"pid":    {playlistID},
		"tracks": {songID},
	})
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
		return fmt.Errorf("加入歌单失败（code %d）", resp.Code)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Login

// LoginQR fetches a fresh login unikey and returns the URL to encode. Scanning
// it with the NetEase app or WeChat completes the login. The TUI renders it at
// the terminal's current size.
func (c *Controller) LoginQR() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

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
		return "expired", nil
	case 801:
		return "waiting", nil
	case 802:
		return "scanned", nil
	case 803:
		c.qrKey = ""
		if resp.Cookie == "" {
			return "", fmt.Errorf("扫码成功但接口没有返回登录 cookie，请重试")
		}
		c.cli.SetCookie(resp.Cookie)
		c.saveCookie(resp.Cookie)
		if ok, err := c.loggedInLocked(); err == nil && !ok {
			return "", fmt.Errorf("扫码成功但 cookie 未被网易云接受，请重试")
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

// ImportCookie adopts a session cookie obtained elsewhere (a pasted MUSIC_U
// value), persists it and verifies it against /login/status.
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

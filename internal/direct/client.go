package direct

import (
	"crypto/md5"
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	defaultBaseURL = "https://music.163.com"
	browserUA      = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"
)

// Client talks directly to music.163.com while exposing the same surface as
// ncm.ServerClient (the NetEaseCloudMusicApi HTTP protocol). It translates each
// server endpoint onto the corresponding public / weapi endpoint and returns
// JSON in the exact shape the shared ncm.Controller expects, so the controller
// cannot tell the difference between a local API server and the real site.
//
// Login cookies are kept in an http.Cookie jar (so anonymous NMTID/__csrf
// cookies set by the login endpoints survive for the whole process) and a
// loginCookie string (so they can be persisted and reported like api mode).
type Client struct {
	base string
	http *http.Client

	deviceID string // stable per-process anonymous device id (52 hex chars)
	realIP   string // derived China IP, sent as X-Real-IP to avoid risk control

	mu          sync.Mutex
	loginCookie string // "MUSIC_U=...; __csrf=..." persisted across runs
}

// NewClient returns a Client pointed at music.163.com.
func NewClient() *Client {
	return newClient(defaultBaseURL)
}

// newClient builds a Client for base (overridable for tests).
func newClient(base string) *Client {
	jar, _ := cookiejar.New(nil)
	c := &Client{
		base:     strings.TrimRight(base, "/"),
		http:     &http.Client{Timeout: 30 * time.Second, Jar: jar},
		deviceID: genDeviceID(),
	}
	c.realIP = cnIP(c.deviceID)
	c.ensureAnonCookies()
	return c
}

// NewClientForTest returns a Client pointed at a local server (for tests).
func NewClientForTest(base string) *Client { return newClient(base) }

// Cookie returns the stored login cookie (MUSIC_U and friends).
func (c *Client) Cookie() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loginCookie
}

// SetCookie stores the login cookie and injects its key/values into the jar so
// they are sent on every subsequent request.
func (c *Client) SetCookie(cookie string) {
	c.mu.Lock()
	c.loginCookie = cookie
	c.mu.Unlock()
	c.injectCookies(cookie)
}

// injectCookies parses "k=v; k2=v2" into the jar for the base host.
func (c *Client) injectCookies(cookie string) {
	if cookie == "" {
		return
	}
	u, err := url.Parse(c.base + "/")
	if err != nil {
		return
	}
	var cookies []*http.Cookie
	for _, part := range strings.Split(cookie, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		cookies = append(cookies, &http.Cookie{Name: k, Value: v, Path: "/"})
	}
	if len(cookies) > 0 {
		c.http.Jar.SetCookies(u, cookies)
	}
}

// Get implements ncm.Client. It translates each NetEaseCloudMusicApi endpoint
// path onto the matching direct music.163.com call.
func (c *Client) Get(path string, q url.Values) ([]byte, error) {
	path = "/" + strings.TrimLeft(path, "/")
	switch path {
	case "/cloudsearch":
		return c.search(q)
	case "/song/detail":
		return c.songDetail(q)
	case "/song/url/client":
		return c.clientSongURL(q)
	case "/song/url":
		return c.weapiPost("/weapi/song/enhance/player/url", map[string]any{"ids": "[" + q.Get("id") + "]", "br": 128000})
	case "/song/url/v1":
		return c.songURL(q)
	case "/lyric":
		return c.lyric(q)
	case "/like":
		return c.like(q)
	case "/user/playlist":
		return c.userPlaylist(q)
	case "/playlist/detail":
		return c.playlistDetail(q)
	case "/record/recent/song":
		return c.recentSongs(q)
	case "/playlist/tracks":
		return c.playlistTracks(q)
	case "/login/qr/key":
		return c.qrKey()
	case "/login/qr/check":
		return c.qrCheck(q)
	case "/login/cellphone":
		return c.cellphoneLogin(q)
	case "/login":
		return c.emailLogin(q)
	case "/login/status":
		return c.loginStatus()
	default:
		return nil, fmt.Errorf("direct: unsupported endpoint %q", path)
	}
}

// ---------------------------------------------------------------------------
// Endpoint translations

func (c *Client) search(q url.Values) ([]byte, error) {
	v := url.Values{
		"s":      {q.Get("keywords")},
		"type":   {"1"},
		"limit":  {orDefault(q.Get("limit"), "30")},
		"offset": {orDefault(q.Get("offset"), "0")},
	}
	return c.get(c.base+"/api/search/get", v)
}

func (c *Client) songDetail(q url.Values) ([]byte, error) {
	return c.get(c.base+"/api/song/detail", url.Values{"ids": {q.Get("ids")}})
}

func (c *Client) songURL(q url.Values) ([]byte, error) {
	level := q.Get("level")
	if level == "" {
		level = "standard"
	}
	data := map[string]any{
		"ids":        "[" + q.Get("id") + "]",
		"level":      level,
		"encodeType": "aac",
	}
	return c.weapiPost("/weapi/song/enhance/player/url/v1", data)
}

func (c *Client) lyric(q url.Values) ([]byte, error) {
	v := url.Values{
		"id": {q.Get("id")},
		"lv": {"-1"},
		"kv": {"-1"},
		"tv": {"-1"},
	}
	return c.get(c.base+"/api/song/lyric", v)
}

func (c *Client) like(q url.Values) ([]byte, error) {
	data := map[string]any{
		"trackId": q.Get("id"),
		"like":    q.Get("like") == "true",
	}
	return c.weapiPost("/weapi/song/like", data)
}

func (c *Client) userPlaylist(q url.Values) ([]byte, error) {
	data := map[string]any{
		"uid":          q.Get("uid"),
		"limit":        1000,
		"offset":       0,
		"includeVideo": true,
	}
	return c.weapiPost("/weapi/user/playlist", data)
}

func (c *Client) playlistDetail(q url.Values) ([]byte, error) {
	data := map[string]any{
		"id": q.Get("id"),
		"n":  100000,
		"s":  8,
	}
	return c.weapiPost("/weapi/v6/playlist/detail", data)
}

func (c *Client) recentSongs(q url.Values) ([]byte, error) {
	data := map[string]any{
		"limit": 100,
		"type":  0,
		"uid":   q.Get("uid"),
	}
	return c.weapiPost("/weapi/v1/play/record", data)
}

func (c *Client) playlistTracks(q url.Values) ([]byte, error) {
	data := map[string]any{
		"op":       q.Get("op"),
		"pid":      q.Get("pid"),
		"trackIds": "[" + q.Get("tracks") + "]",
		"imme":     true,
	}
	return c.weapiPost("/weapi/playlist/manipulate/tracks", data)
}

func (c *Client) qrKey() ([]byte, error) {
	body, err := c.weapiPost("/weapi/login/qrcode/unikey", map[string]any{"type": 3})
	if err != nil {
		return nil, err
	}
	var unikey string
	var flat struct {
		Unikey string `json:"unikey"`
	}
	if json.Unmarshal(body, &flat) == nil && flat.Unikey != "" {
		unikey = flat.Unikey
	} else {
		var nested struct {
			Data struct {
				Unikey string `json:"unikey"`
			} `json:"data"`
		}
		if json.Unmarshal(body, &nested) == nil {
			unikey = nested.Data.Unikey
		}
	}
	if unikey == "" {
		return nil, fmt.Errorf("direct: empty qr unikey (resp=%s)", body)
	}
	return json.Marshal(map[string]any{"data": map[string]any{"unikey": unikey}})
}

func (c *Client) qrCheck(q url.Values) ([]byte, error) {
	body, err := c.weapiPost("/weapi/login/qrcode/client/login", map[string]any{"type": 3, "key": q.Get("key")})
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if json.Unmarshal(body, &m) != nil {
		return body, nil
	}
	if code, ok := m["code"].(float64); ok && int(code) == 803 {
		if ck := c.jarCookieString(); ck != "" {
			m["cookie"] = ck
			if rebuilt, err := json.Marshal(m); err == nil {
				return rebuilt, nil
			}
		}
	}
	return body, nil
}

// jarCookieString returns the session cookies (MUSIC_U/__csrf/MUSIC_A) for the
// base host, as a "k=v; k2=v2" string.
func (c *Client) jarCookieString() string {
	u, err := url.Parse(c.base + "/")
	if err != nil {
		return ""
	}
	var parts []string
	for _, ck := range c.http.Jar.Cookies(u) {
		switch ck.Name {
		case "MUSIC_U", "__csrf", "MUSIC_A":
			if ck.Value != "" {
				parts = append(parts, ck.Name+"="+ck.Value)
			}
		}
	}
	return strings.Join(parts, "; ")
}

func (c *Client) cellphoneLogin(q url.Values) ([]byte, error) {
	data := map[string]any{
		"phone":         q.Get("phone"),
		"countrycode":   "86",
		"password":      md5Hex(q.Get("password")),
		"rememberLogin": "true",
	}
	return c.weapiPost("/weapi/login/cellphone", data)
}

func (c *Client) emailLogin(q url.Values) ([]byte, error) {
	data := map[string]any{
		"username":      q.Get("email"),
		"password":      md5Hex(q.Get("password")),
		"rememberLogin": "true",
	}
	return c.weapiPost("/weapi/login", data)
}

func (c *Client) loginStatus() ([]byte, error) {
	body, err := c.weapiPost("/weapi/w/nuser/account/get", map[string]any{})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Account json.RawMessage `json:"account"`
		Profile json.RawMessage `json:"profile"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	if len(resp.Account) == 0 {
		resp.Account = json.RawMessage("null")
	}
	if len(resp.Profile) == 0 {
		resp.Profile = json.RawMessage("null")
	}
	// Rewrap to the controller's expected {data:{account, profile}} shape.
	return json.Marshal(map[string]any{
		"data": map[string]json.RawMessage{"account": resp.Account, "profile": resp.Profile},
	})
}

// ---------------------------------------------------------------------------
// Low-level HTTP

func (c *Client) get(u string, v url.Values) ([]byte, error) {
	if len(v) > 0 {
		u += "?" + v.Encode()
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	c.setHeaders(req)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("direct: %s returned status %d", u, resp.StatusCode)
	}
	return body, nil
}

func (c *Client) weapiPost(path string, data map[string]any) ([]byte, error) {
	params, encSecKey, err := weapiParams(data)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	form.Set("params", params)
	form.Set("encSecKey", encSecKey)

	req, err := http.NewRequest(http.MethodPost, c.base+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.setHeaders(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("direct: %s returned status %d", path, resp.StatusCode)
	}
	return body, nil
}

func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Referer", c.base+"/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("X-Real-IP", c.realIP)
	req.Header.Set("X-Forwarded-For", c.realIP)
}

// genDeviceID returns a 52-char uppercase-hex device id (mirrors api-enhanced
// generateDeviceId).
func genDeviceID() string {
	const hexChars = "0123456789ABCDEF"
	b := make([]byte, 52)
	buf := make([]byte, 52)
	_, _ = crand.Read(buf)
	for i := range b {
		b[i] = hexChars[int(buf[i])%16]
	}
	return string(b)
}

// cnIP derives a stable China IP from the device id, sent as X-Real-IP so
// NetEase's risk control (which would otherwise return 8821) sees a CN client.
func cnIP(deviceID string) string {
	seed := 0
	for i := 0; i < 8 && i < len(deviceID); i++ {
		seed = seed*16 + hexVal(deviceID[i])
	}
	return fmt.Sprintf("116.%d.%d.%d", 25+seed%70, 1+(seed/70)%255, 1+(seed/(70*255))%255)
}

func hexVal(ch byte) int {
	switch {
	case ch >= '0' && ch <= '9':
		return int(ch - '0')
	case ch >= 'A' && ch <= 'F':
		return int(ch-'A') + 10
	}
	return 0
}

// ensureAnonCookies injects the anonymous device context cookies that the login
// endpoints expect (mirrors api-enhanced processCookieObject).
func (c *Client) ensureAnonCookies() {
	nuid := randomHex(32)
	now := time.Now().UnixMilli()
	rand6 := randomLower(6)
	c.injectCookieMap(map[string]string{
		"deviceId":      c.deviceID,
		"os":            "pc",
		"appver":        "3.1.17.204416",
		"osver":         "Microsoft-Windows-10-Professional-build-19045-64bit",
		"channel":       "netease",
		"__remember_me": "true",
		"_ntes_nuid":    nuid,
		"_ntes_nnid":    fmt.Sprintf("%s,%d", nuid, now),
		"WNMCID":        fmt.Sprintf("%s.%d.01.0", rand6, now),
		"WEVNSM":        "1.0.0",
	})
}

// injectCookieMap adds each key/value as a host cookie for the base host.
func (c *Client) injectCookieMap(m map[string]string) {
	u, err := url.Parse(c.base + "/")
	if err != nil {
		return
	}
	var cookies []*http.Cookie
	for k, v := range m {
		cookies = append(cookies, &http.Cookie{Name: k, Value: v, Path: "/"})
	}
	if len(cookies) > 0 {
		c.http.Jar.SetCookies(u, cookies)
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := crand.Read(b); err != nil {
		return fmt.Sprintf("%064x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func randomLower(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, n)
	if _, err := crand.Read(b); err != nil {
		for i := range b {
			b[i] = letters[i%len(letters)]
		}
		return string(b)
	}
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return string(b)
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

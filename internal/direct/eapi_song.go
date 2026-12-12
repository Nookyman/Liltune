package direct

import (
	"crypto/aes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The client playback endpoint accepts an encrypted form and the same
// session cookie as the web endpoint. The server decides playback rights.
func (c *Client) clientSongURL(q url.Values) ([]byte, error) {
	const path = "/api/song/enhance/player/url/v1"
	header := map[string]string{"os": "pc", "deviceId": c.deviceID, "requestId": strconv.FormatInt(time.Now().UnixNano(), 10)}
	base, err := url.Parse(c.base)
	if err != nil {
		return nil, err
	}
	for _, cookie := range c.http.Jar.Cookies(base) {
		switch cookie.Name {
		case "MUSIC_U", "MUSIC_A", "__csrf", "os", "appver":
			header[cookie.Name] = cookie.Value
		}
	}
	body, err := json.Marshal(map[string]any{"ids": "[" + q.Get("id") + "]", "level": q.Get("level"), "encodeType": "flac", "header": header})
	if err != nil {
		return nil, err
	}
	digest := md5.Sum([]byte("nobody" + path + "use" + string(body) + "md5forencrypt"))
	plain := pkcs7Pad([]byte(fmt.Sprintf("%s-36cd479b6b5-%s-36cd479b6b5-%x", path, body, digest)), aes.BlockSize)
	cipher, err := aes.NewCipher([]byte("e82ckenh8dichen8"))
	if err != nil {
		return nil, err
	}
	for i := 0; i < len(plain); i += aes.BlockSize {
		cipher.Encrypt(plain[i:i+aes.BlockSize], plain[i:i+aes.BlockSize])
	}
	host := c.base
	if host == defaultBaseURL {
		host = "https://interface3.music.163.com"
	}
	form := url.Values{"params": {strings.ToUpper(hex.EncodeToString(plain))}}
	req, err := http.NewRequest(http.MethodPost, host+"/eapi/song/enhance/player/url/v1", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", c.base+"/")
	req.Header.Set("User-Agent", browserUA)
	// On the separate interface host, explicitly carry host-only session cookies.
	if host != c.base {
		for _, cookie := range c.http.Jar.Cookies(base) {
			req.AddCookie(cookie)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("播放接口返回 HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

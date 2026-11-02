package web

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
)

// NetEase "weapi" request encryption. The endpoints used by the current web
// login page (weapi/login/qrcode/*) require params encrypted with AES-128-CBC
// plus an RSA-derived encSecKey. These constants are the fixed public values
// used by every client.
const (
	weapiAESKey  = "0CoJUm6Qyw8W8jud"
	weapiIV      = "0102030405060708"
	weapiPubKey  = "010001"
	weapiModulus = "00e0b509f6259df8642dbc35662901477df22677ec152b5ff68ace615bb7b725152b3ab17a876aea8a5aa76d2e417629ec4ee341f56135fccf695280104e0312ecbda92557c93870114af6c9d05c4f7f0c3685b7a46bee255932575cce10b424d813cfe4875d3e82047b97ddef52741d546b8e289dc6935b3ece0462db0a22b8e7"
)

// weapiPost sends an encrypted POST to music.163.com and returns the decoded
// JSON body plus any Set-Cookie values from the response.
func (c *Controller) weapiPost(path string, data map[string]any) (map[string]any, []*http.Cookie, error) {
	if c.csrfToken != "" {
		data["csrf_token"] = c.csrfToken
	}
	params, encSecKey := weapiParams(data)
	form := url.Values{}
	form.Set("params", params)
	form.Set("encSecKey", encSecKey)

	req, err := http.NewRequest(http.MethodPost, "https://music.163.com"+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Referer", "https://music.163.com/")
	if c.csrfToken != "" {
		req.Header.Set("Cookie", "__csrf="+c.csrfToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, nil, err
	}
	return out, resp.Cookies(), nil
}

// weapiParams builds the two form fields (params, encSecKey) for a weapi call.
func weapiParams(data map[string]any) (string, string) {
	body, _ := json.Marshal(data)
	secretKey := randomString(16)
	params := aesEncrypt(aesEncrypt(string(body), weapiAESKey, weapiIV), secretKey, weapiIV)
	encSecKey := rsaEncrypt(secretKey)
	return params, encSecKey
}

func aesEncrypt(plaintext, key, iv string) string {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return ""
	}
	padded := pkcs7Pad([]byte(plaintext), aes.BlockSize)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, []byte(iv)).CryptBlocks(out, padded)
	return base64.StdEncoding.EncodeToString(out)
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	pad := blockSize - len(data)%blockSize
	return append(data, bytes.Repeat([]byte{byte(pad)}, pad)...)
}

// rsaEncrypt mirrors NetEase's custom RSA step: reverse the text, hex-encode it,
// and compute text^pubKey mod modulus.
func rsaEncrypt(text string) string {
	b := []byte(text)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	hexText := hex.EncodeToString(b)

	biText, _ := new(big.Int).SetString(hexText, 16)
	biEx, _ := new(big.Int).SetString(weapiPubKey, 16)
	biMod, _ := new(big.Int).SetString(weapiModulus, 16)
	ret := new(big.Int).Exp(biText, biEx, biMod)
	return fmt.Sprintf("%0256x", ret)
}

func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}

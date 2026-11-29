// Package direct talks to music.163.com directly (search, song URLs, lyrics,
// login) so the player needs neither a Chromium browser nor a separately-run
// NetEaseCloudMusicApi server. It reuses the shared ncm.Controller, so playback,
// queue management and the QR-login polling logic are identical to api mode.
package direct

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
)

// NetEase "weapi" request encryption. The web API expects params encrypted with
// AES-128-CBC plus an RSA-derived encSecKey. These are the fixed public values
// every client uses.
const (
	weapiAESKey  = "0CoJUm6Qyw8W8jud"
	weapiIV      = "0102030405060708"
	weapiPubKey  = "010001"
	weapiModulus = "00e0b509f6259df8642dbc35662901477df22677ec152b5ff68ace615bb7b725152b3ab17a876aea8a5aa76d2e417629ec4ee341f56135fccf695280104e0312ecbda92557c93870114af6c9d05c4f7f0c3685b7a46bee255932575cce10b424d813cfe4875d3e82047b97ddef52741d546b8e289dc6935b3ece0462db0a22b8e7"
)

// weapiParams builds the two form fields (params, encSecKey) for a weapi call.
func weapiParams(data map[string]any) (string, string, error) {
	body, err := json.Marshal(data)
	if err != nil {
		return "", "", err
	}
	secretKey := randomString(16)
	params := aesEncrypt(aesEncrypt(string(body), weapiAESKey, weapiIV), secretKey, weapiIV)
	encSecKey := rsaEncrypt(secretKey)
	return params, encSecKey, nil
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

// randomString returns n characters drawn from the alphabet NetEase's own
// clients use for the per-request secret key. crypto/rand keeps each request's
// key unique (a fixed key would still decrypt, but uniqueness is what the
// server's replay protection expects).
func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failure is extraordinarily rare; fall back to a zero-free
		// deterministic fill so the caller can still proceed.
		for i := range b {
			b[i] = byte(i)
		}
	}
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return string(b)
}

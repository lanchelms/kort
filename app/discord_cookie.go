package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

func (d *DiscordAuth) signCookie(name, value string, lifetime time.Duration) string {
	payload := strconv.FormatInt(time.Now().Add(lifetime).Unix(), 10) + "." + value
	return payload + "." + base64.RawURLEncoding.EncodeToString(d.cookieMAC(name, payload))
}

func (d *DiscordAuth) verifyCookie(name, cookie string) string {
	index := strings.LastIndexByte(cookie, '.')
	if index < 0 {
		return ""
	}
	payload := cookie[:index]
	signature, err := base64.RawURLEncoding.DecodeString(cookie[index+1:])
	if err != nil || !hmac.Equal(signature, d.cookieMAC(name, payload)) {
		return ""
	}
	expiration, value, ok := strings.Cut(payload, ".")
	until, err := strconv.ParseInt(expiration, 10, 64)
	if !ok || err != nil || !time.Now().Before(time.Unix(until, 0)) {
		return ""
	}
	return value
}

func (d *DiscordAuth) cookieMAC(name, payload string) []byte {
	mac := hmac.New(sha256.New, d.cookieKey)
	mac.Write([]byte(name + "\x00" + payload))
	return mac.Sum(nil)
}

// The state binds the callback to the attempt cookie without exposing its PKCE verifier.
func discordAttemptState(cookie string) string {
	digest := sha256.Sum256([]byte(cookie))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

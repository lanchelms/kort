package app

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDiscordSignIn(t *testing.T) {
	var membership atomic.Value
	membership.Store(`{"roles":["3","4"],"user":{"id":"42"}}`)
	var exchanges atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			exchanges.Add(1)
			verifier := sha256.Sum256([]byte(r.FormValue("code_verifier")))
			if base64.RawURLEncoding.EncodeToString(verifier[:]) != r.FormValue("code") {
				http.Error(w, "invalid verifier", http.StatusBadRequest)
				return
			}
			_, _ = fmt.Fprint(w, `{"access_token":"access","token_type":"Bearer","refresh_token":"discard"}`)
		case "/users/@me":
			_, _ = fmt.Fprint(w, `{"id":"42","username":"mapper"}`)
		case "/users/@me/guilds/2/member":
			if r.Header.Get("Authorization") != "Bearer access" {
				http.Error(w, "missing token", http.StatusUnauthorized)
				return
			}
			body := membership.Load().(string)
			switch body {
			case "missing":
				w.WriteHeader(404)
			case "limited":
				w.WriteHeader(429)
			default:
				_, _ = fmt.Fprint(w, body)
			}
		default:
			w.WriteHeader(404)
		}
	}))
	defer provider.Close()

	dir := t.TempDir()
	config := filepath.Join(dir, "discord.toml")
	require.NoError(t, os.WriteFile(config, []byte("client_id = \"1\"\nguild_id = \"2\"\n[roles]\n\"3\" = [\"u\"]\n\"4\" = [\"u\", \"d\"]\n\"5\" = []\n"), 0600))
	d, err := LoadDiscordAuth(config, "https://kort.example", "secret")
	require.NoError(t, err)
	d.oauth.Endpoint.TokenURL = provider.URL + "/token"
	d.api = provider.URL
	store := NewStore(filepath.Join(dir, "kort.db"), "users", "polys")
	defer store.Cleanup()
	mux := NewRouter(NewService(store, d)).Mux()
	request := func(method, path, origin, bearer string, cookie *http.Cookie) *http.Response {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if bearer != "" {
			r.Header.Set("Authorization", bearer)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Result()
	}
	begin := func() (string, *http.Cookie) {
		t.Helper()
		res := request("GET", "/auth/discord/login", "", "", nil)
		defer res.Body.Close()
		require.Equal(t, "no-store", res.Header.Get("Cache-Control"))
		redirect, err := res.Location()
		require.NoError(t, err)
		cookies := res.Cookies()
		require.Len(t, cookies, 1)
		require.Equal(t, "S256", redirect.Query().Get("code_challenge_method"))
		require.NotEmpty(t, redirect.Query().Get("state"))
		require.NotContains(t, redirect.RawQuery, d.verifyCookie(attemptCookie, cookies[0].Value))
		params := url.Values{"state": {redirect.Query().Get("state")}, "code": {redirect.Query().Get("code_challenge")}, "iss": {discordIssuer}}
		return callbackPath + "?" + params.Encode(), cookies[0]
	}
	login := func(expected string) *http.Cookie {
		t.Helper()
		path, attempt := begin()
		res := request("GET", path, "", "", attempt)
		defer res.Body.Close()
		require.Equal(t, "no-store", res.Header.Get("Cache-Control"))
		require.Equal(t, "/?discord="+expected, res.Header.Get("Location"))
		for _, cookie := range res.Cookies() {
			if cookie.Name == sessionCookie {
				require.True(t, cookie.HttpOnly && cookie.Secure)
				require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
				require.Equal(t, int(sessionLifetime.Seconds()), cookie.MaxAge)
				return cookie
			}
		}
		return nil
	}
	path, attempt := begin()
	res := request("GET", path, "", "", nil)
	require.Equal(t, "/?discord=failed", res.Header.Get("Location"))
	_ = res.Body.Close()
	res = request("GET", path, "", "", attempt)
	require.Equal(t, "/?discord=ok", res.Header.Get("Location"))
	require.Equal(t, attemptCookie, res.Cookies()[0].Name)
	require.Negative(t, res.Cookies()[0].MaxAge)
	_ = res.Body.Close()
	res = request("GET", path, "", "", nil)
	require.Equal(t, "/?discord=failed", res.Header.Get("Location"))
	_ = res.Body.Close()
	require.EqualValues(t, 1, exchanges.Load())

	original, err := store.Users().Get("discord:42")
	require.NoError(t, err)
	require.Equal(t, []AccessRight{Update, Delete}, original.Rights)
	membership.Store(`{"roles":["5"]}`)
	session := login("ok")
	require.NotNil(t, session)
	updated, err := store.Users().Get("discord:42")
	require.NoError(t, err)
	require.Empty(t, updated.Rights)
	require.True(t, original.Created.Equal(updated.Created))
	require.Error(t, setUserRights(store, "discord:42", []AccessRight{Update}))

	for _, tc := range []struct {
		method, path, origin, bearer string
		status                       int
	}{
		{"GET", "/auth/session", "", "", 200},
		{"GET", "/users/", "", "", 200},
		{"GET", "/users/", "", "Bearer invalid", 401},
		{"PUT", "/ping/", "https://other.example", "", 403},
	} {
		res := request(tc.method, tc.path, tc.origin, tc.bearer, session)
		require.Equal(t, tc.status, res.StatusCode)
		require.Equal(t, "no-store", res.Header.Get("Cache-Control"))
		_ = res.Body.Close()
	}

	for _, tc := range []struct{ body, outcome string }{
		{"missing", "denied"},
		{`{"roles":["99"]}`, "denied"},
		{`{"pending":true,"roles":["3"]}`, "denied"},
		{"limited", "failed"},
		{"{", "failed"},
	} {
		membership.Store(tc.body)
		require.Nil(t, login(tc.outcome))
	}
	reloaded, err := LoadDiscordAuth(config, d.origin, "secret")
	require.NoError(t, err)
	mux = NewRouter(NewService(store, reloaded)).Mux()
	res = request("GET", "/users/", "", "", session)
	require.Equal(t, 200, res.StatusCode)
	_ = res.Body.Close()

	for _, value := range []string{
		session.Value + "a",
		d.signCookie(sessionCookie, "discord:42", -time.Second),
		d.signCookie(attemptCookie, "discord:42", time.Minute),
	} {
		res = request("GET", "/users/", "", "", &http.Cookie{Name: sessionCookie, Value: value})
		require.Equal(t, 401, res.StatusCode)
		_ = res.Body.Close()
	}

	res = request("POST", "/auth/logout", d.origin, "", session)
	require.Equal(t, 204, res.StatusCode)
	require.Equal(t, "no-store", res.Header.Get("Cache-Control"))
	require.Len(t, res.Cookies(), 2)
	require.Equal(t, sessionCookie, res.Cookies()[0].Name)
	require.Equal(t, attemptCookie, res.Cookies()[1].Name)
	for _, cookie := range res.Cookies() {
		require.Negative(t, cookie.MaxAge)
	}
	_ = res.Body.Close()
	res = request("GET", "/users/", "", "", nil)
	require.Equal(t, 401, res.StatusCode)
	_ = res.Body.Close()
}

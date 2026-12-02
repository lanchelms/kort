package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"golang.org/x/oauth2"
)

const (
	discordPrefix   = "discord:"
	discordIssuer   = "https://discord.com"
	sessionCookie   = "__Host-kort-session"
	attemptCookie   = "__Host-kort-oauth"
	callbackPath    = "/auth/discord/callback"
	sessionLifetime = 8 * time.Hour
	attemptLifetime = 5 * time.Minute
)

type discordConfig struct {
	ClientID string                   `toml:"client_id"`
	GuildID  string                   `toml:"guild_id"`
	Roles    map[string][]AccessRight `toml:"roles"`
}

type DiscordAuth struct {
	config    discordConfig
	origin    string
	oauth     oauth2.Config
	api       string
	cookieKey []byte
}

func snowflake(id string) bool {
	n, err := strconv.ParseUint(id, 10, 64)
	return err == nil && n != 0 && strconv.FormatUint(n, 10) == id
}

func LoadDiscordAuth(path, origin, secret string) (*DiscordAuth, error) {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || origin != "https://"+parsed.Host {
		return nil, errors.New("invalid public origin: Discord sign-in requires --public-origin with an HTTPS origin")
	}
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("KORT_DISCORD_CLIENT_SECRET is required")
	}
	var config discordConfig
	meta, err := toml.DecodeFile(path, &config)
	if err != nil {
		return nil, errors.New("unable to read Discord TOML configuration")
	}
	if len(meta.Undecoded()) != 0 || !snowflake(config.ClientID) || !snowflake(config.GuildID) || len(config.Roles) == 0 {
		return nil, errors.New("invalid Discord configuration fields, IDs, or role map")
	}
	for role, rights := range config.Roles {
		if !snowflake(role) || role == config.GuildID {
			return nil, errors.New("invalid Discord role ID (use an assigned role)")
		}
		for _, right := range rights {
			switch right {
			case Create, Read, Update, Delete:
			default:
				return nil, errors.New("unknown Kort permission in Discord role map")
			}
		}
	}
	key := hmac.New(sha256.New, []byte(secret))
	key.Write([]byte("kort Discord cookies v1\x00" + origin + "\x00" + config.ClientID + "\x00" + config.GuildID))
	return &DiscordAuth{
		config: config, origin: origin, api: discordIssuer + "/api/v10", cookieKey: key.Sum(nil),
		oauth: oauth2.Config{
			ClientID: config.ClientID, ClientSecret: secret,
			RedirectURL: origin + callbackPath,
			Scopes:      []string{"identify", "guilds.members.read"},
			Endpoint:    oauth2.Endpoint{AuthURL: discordIssuer + "/oauth2/authorize", TokenURL: discordIssuer + "/api/oauth2/token", AuthStyle: oauth2.AuthStyleInHeader},
		},
	}, nil
}

func discordCookie(w http.ResponseWriter, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: age, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func cookieValue(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func (d *DiscordAuth) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	verifier := oauth2.GenerateVerifier()
	attempt := d.signCookie(attemptCookie, verifier, attemptLifetime)
	discordCookie(w, attemptCookie, attempt, int(attemptLifetime.Seconds()))
	http.Redirect(w, r, d.oauth.AuthCodeURL(discordAttemptState(attempt), oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("prompt", "none")), http.StatusSeeOther)
}

func (s *Service) discordCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	d := s.discord
	query := r.URL.Query()
	attempt := cookieValue(r, attemptCookie)
	if attempt == "" || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(discordAttemptState(attempt))) != 1 {
		http.Redirect(w, r, "/?discord=failed", http.StatusSeeOther)
		return
	}
	discordCookie(w, attemptCookie, "", -1)
	verifier := d.verifyCookie(attemptCookie, attempt)
	if verifier == "" || query.Get("iss") != discordIssuer || query.Get("code") == "" || query.Has("error") {
		http.Redirect(w, r, "/?discord=failed", http.StatusSeeOther)
		return
	}
	user, err := d.discordUser(r, query.Get("code"), verifier)
	if err != nil {
		outcome := "/?discord=failed"
		if errors.Is(err, errDiscordDenied) {
			outcome = "/?discord=denied"
		}
		http.Redirect(w, r, outcome, http.StatusSeeOther)
		return
	}
	if err := s.store.upsertDiscord(user); err != nil {
		http.Redirect(w, r, "/?discord=failed", http.StatusSeeOther)
		return
	}
	session := d.signCookie(sessionCookie, user.UserID, sessionLifetime)
	discordCookie(w, sessionCookie, session, int(sessionLifetime.Seconds()))
	http.Redirect(w, r, "/?discord=ok", http.StatusSeeOther)
}

var errDiscordDenied = errors.New("access denied by Discord membership policy")

func (d *DiscordAuth) discordUser(r *http.Request, code, verifier string) (*User, error) {
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ctx := r.Context()
	token, err := d.oauth.Exchange(context.WithValue(ctx, oauth2.HTTPClient, client), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, err
	}
	var profile struct {
		ID         string
		Username   string
		GlobalName string `json:"global_name"`
	}
	if err := d.fetch(r, client, token, "/users/@me", &profile); err != nil {
		return nil, err
	}
	if !snowflake(profile.ID) || profile.Username == "" {
		return nil, errors.New("invalid Discord profile")
	}
	var member struct {
		Pending bool
		Roles   []string
		User    *struct{ ID string }
	}
	if err := d.fetch(r, client, token, "/users/@me/guilds/"+d.config.GuildID+"/member", &member); err != nil {
		var status discordAPIStatus
		if errors.As(err, &status) && status == http.StatusNotFound {
			return nil, errDiscordDenied
		}
		return nil, err
	}
	if member.User != nil && member.User.ID != profile.ID {
		return nil, errors.New("member identity mismatch in Discord response")
	}
	rights := make([]AccessRight, 0)
	matched := false
	seen := make(map[AccessRight]bool)
	for _, role := range member.Roles {
		mapped, ok := d.config.Roles[role]
		matched = matched || ok
		for _, right := range mapped {
			seen[right] = true
		}
	}
	if member.Pending || !matched {
		return nil, errDiscordDenied
	}
	for _, right := range []AccessRight{Create, Read, Update, Delete} {
		if seen[right] {
			rights = append(rights, right)
		}
	}
	name := profile.GlobalName
	if name == "" {
		name = profile.Username
	}
	return &User{UserID: discordPrefix + profile.ID, Name: name, Rights: rights, Created: time.Now()}, nil
}

type discordAPIStatus int

func (status discordAPIStatus) Error() string {
	return fmt.Sprintf("unexpected Discord API status %d", status)
}

func (d *DiscordAuth) fetch(r *http.Request, client *http.Client, token *oauth2.Token, path string, out any) error {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, d.api+path, nil)
	if err != nil {
		return err
	}
	token.SetAuthHeader(req)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return discordAPIStatus(res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil {
		return err
	}
	if len(body) > 1<<20 {
		return errors.New("oversized Discord response")
	}
	return json.Unmarshal(body, out)
}

func (s *Service) sessionStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.encode(w, struct {
		Discord bool  `json:"discord"`
		User    *User `json:"user"`
	}{s.discord != nil, s.authenticatedUser(r)}, nil)
}

func (d *DiscordAuth) logout(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != d.origin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	discordCookie(w, sessionCookie, "", -1)
	discordCookie(w, attemptCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

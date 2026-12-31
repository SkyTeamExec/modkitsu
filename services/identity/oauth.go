package main

import (
	"cmp"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	flowCookie  = "__Host-oauth"
	flowTTL     = 10 * time.Minute
	maxRedirect = 2000
)

type providerConfig struct {
	ClientID, ClientSecret     string
	AuthURL, TokenURL, UserURL string
	scopes                     []string
	realNames                  bool // knows people by a name they may not want on a public page
}

// providerOrder is how the sign-in page shows them.
var providerOrder = []string{"github", "discord", "google", "gitlab", "microsoft", modrinth, steam}

// Requested are the identity and the address for notifications. From providers that
// know real names we take nothing but those two.
var providerDefaults = map[string]providerConfig{
	"github": {AuthURL: "https://github.com/login/oauth/authorize", TokenURL: "https://github.com/login/oauth/access_token",
		UserURL: "https://api.github.com/user", scopes: []string{"user:email"}},
	"discord": {AuthURL: "https://discord.com/oauth2/authorize", TokenURL: "https://discord.com/api/oauth2/token",
		UserURL: "https://discord.com/api/users/@me", scopes: []string{"identify", "email"}},
	"google": {AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token",
		UserURL: "https://openidconnect.googleapis.com/v1/userinfo", scopes: []string{"openid", "email"}, realNames: true},
	"gitlab": {AuthURL: "https://gitlab.com/oauth/authorize", TokenURL: "https://gitlab.com/oauth/token",
		UserURL: "https://gitlab.com/api/v4/user", scopes: []string{"read_user"}},
	"microsoft": {AuthURL: "https://login.microsoftonline.com/consumers/oauth2/v2.0/authorize",
		TokenURL: "https://login.microsoftonline.com/consumers/oauth2/v2.0/token",
		UserURL:  "https://graph.microsoft.com/oidc/userinfo", scopes: []string{"openid", "email"}, realNames: true},
	modrinth: {AuthURL: "https://modrinth.com/auth/authorize", TokenURL: "https://api.modrinth.com/_internal/oauth/token",
		UserURL: "https://api.modrinth.com/v2/user", scopes: []string{"USER_READ", "USER_READ_EMAIL"}},
	steam: {AuthURL: "https://steamcommunity.com/openid/login", TokenURL: "https://steamcommunity.com/openid/login",
		UserURL: "https://api.steampowered.com/ISteamUser/GetPlayerSummaries/v2/"},
}

// flow travels encrypted in a cookie between start and callback, which binds the
// state and the PKCE verifier to the browser that started signing in.
type flow struct {
	Provider, State, Verifier, Redirect string
	Expires                             time.Time
	// Link is who asked to add this provider to their account; nil when signing in.
	Link uuid.UUID
}

// modrinth is not only for signing in: catalog copies the projects of whoever links it.
const modrinth = "modrinth"

// secretHeader puts the client secret where Modrinth wants it, next to the usual place.
type secretHeader string

func (s secretHeader) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", string(s))
	return http.DefaultTransport.RoundTrip(r)
}

type profile struct{ id, username, name, avatar, email string }

func (a *api) oauthConfig(name string, p providerConfig) *oauth2.Config {
	scopes := p.scopes
	if scopes == nil {
		scopes = providerDefaults[name].scopes
	}
	return &oauth2.Config{
		ClientID: p.ClientID, ClientSecret: p.ClientSecret, Scopes: scopes,
		// A fixed style: auto detection may send the single use code twice.
		Endpoint:    oauth2.Endpoint{AuthURL: p.AuthURL, TokenURL: p.TokenURL, AuthStyle: oauth2.AuthStyleInParams},
		RedirectURL: a.PublicURL + "/v1/auth/" + name + "/callback",
	}
}

// localPath accepts only a path on the web app, so sign-in cannot redirect elsewhere.
func localPath(s string) (string, bool) {
	if s == "" {
		return "/", true
	}
	if len(s) > maxRedirect || s[0] != '/' || strings.HasPrefix(s, "//") || strings.ContainsRune(s, '\\') ||
		strings.ContainsFunc(s, unicode.IsControl) {
		return "", false
	}
	u, err := url.Parse(s)
	return s, err == nil && u.Scheme == "" && u.Host == ""
}

// listProviders tells the sign-in page which ones are set up here.
func (a *api) listProviders(w http.ResponseWriter, _ *http.Request) {
	items := slices.DeleteFunc(slices.Clone(providerOrder), func(name string) bool { _, ok := a.Providers[name]; return !ok })
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *api) start(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("provider")
	p, ok := a.Providers[name]
	if !ok {
		notFound(w)
		return
	}
	redirect, ok := localPath(r.URL.Query().Get("redirect"))
	if !ok {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid_redirect", "redirect must be a path such as /projects")
		return
	}
	to, err := a.leave(w, name, p, redirect, uuid.Nil)
	if err != nil {
		internalError(w, r, err)
		return
	}
	http.Redirect(w, r, to, http.StatusFound)
}

// leave begins a flow: it sets its cookie and returns the address at the provider.
func (a *api) leave(w http.ResponseWriter, name string, p providerConfig, redirect string, link uuid.UUID) (string, error) {
	f := flow{name, newSecret(), oauth2.GenerateVerifier(), redirect, time.Now().Add(flowTTL), link}
	raw, err := json.Marshal(f)
	if err == nil {
		raw, err = a.seal(raw, flowCookie)
	}
	if err != nil {
		return "", err
	}
	setCookie(w, flowCookie, base64.RawURLEncoding.EncodeToString(raw), flowTTL)
	if name == steam {
		return a.steamURL(p, f.State), nil
	}
	return a.oauthConfig(name, p).AuthCodeURL(f.State, oauth2.S256ChallengeOption(f.Verifier)), nil
}

func (a *api) readFlow(r *http.Request) (f flow, ok bool) {
	c, err := r.Cookie(flowCookie)
	if err != nil {
		return f, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return f, false
	}
	if raw, err = a.open(raw, flowCookie); err != nil || json.Unmarshal(raw, &f) != nil {
		return f, false
	}
	return f, time.Now().Before(f.Expires) && f.Provider == r.PathValue("provider") &&
		subtle.ConstantTimeCompare([]byte(f.State), []byte(r.URL.Query().Get("state"))) == 1
}

func (a *api) callback(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("provider")
	p, ok := a.Providers[name]
	if !ok {
		notFound(w)
		return
	}
	f, ok := a.readFlow(r)
	if !ok {
		if !a.backToSignIn(w, r, "expired", "") {
			httpx.WriteProblem(w, http.StatusBadRequest, "invalid_state", "sign-in expired or was not started here; try again")
		}
		return
	}
	setCookie(w, flowCookie, "", -1)
	q := r.URL.Query()
	if q.Get("error") == "access_denied" || (name == steam && q.Get("openid.mode") == "cancel") {
		a.flowFailed(w, r, "cancelled", f)
		return
	}
	var prof profile
	var err error
	if name == steam {
		prof, err = a.steamProfile(r.Context(), p, q, f.State)
	} else {
		prof, err = a.fetchProfile(r.Context(), name, p, q.Get("code"), f.Verifier)
	}
	if err != nil {
		slog.WarnContext(r.Context(), "sign-in failed", "provider", name, "error", err)
		a.flowFailed(w, r, "failed", f)
		return
	}
	if f.Link != uuid.Nil {
		a.finishLink(w, r, f, prof)
		return
	}
	with, err := a.sameAddress(r.Context(), name, prof)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if len(with) > 0 {
		a.askFirst(w, r, f, prof)
		return
	}
	a.enter(w, r, name, prof, f.Redirect)
}

// enter signs somebody in as who the provider confirmed, with a new account if they have none.
func (a *api) enter(w http.ResponseWriter, r *http.Request, name string, prof profile, to string) {
	userID, created, err := a.findOrCreate(r.Context(), name, prof)
	if err != nil {
		internalError(w, r, err)
		return
	}
	// Never carry a previous session over, and use the chance to drop expired ones.
	var old []byte
	if c, err := r.Cookie(auth.SessionCookie); err == nil {
		old = digest(c.Value)
	}
	if _, err := a.pool.Exec(r.Context(),
		"DELETE FROM sessions WHERE token_hash = $1 OR (user_id = $2 AND expires_at <= now())", old, userID); err != nil {
		internalError(w, r, err)
		return
	}
	if err := a.newSession(r.Context(), w, userID, device(r.UserAgent())); err != nil {
		internalError(w, r, err)
		return
	}
	a.importAvatar(r.Context(), userID, a.Providers[name], prof.avatar)
	if created && providerDefaults[name].realNames {
		// They have a made up name; the page lets them choose their own.
		to = "/settings?" + url.Values{"welcome": {"1"}, "next": {to}}.Encode()
	}
	http.Redirect(w, r, a.WebURL+to, http.StatusSeeOther)
}

// backToSignIn sends a browser to the sign-in page, which explains the problem.
// Other clients get JSON. next comes from the sealed flow, never from the request.
func (a *api) backToSignIn(w http.ResponseWriter, r *http.Request, problem, next string) bool {
	if !strings.Contains(r.Header.Get("Accept"), "text/html") {
		return false
	}
	q := url.Values{"problem": {problem}}
	if next != "" {
		q.Set("next", next)
	}
	http.Redirect(w, r, a.WebURL+"/signin?"+q.Encode(), http.StatusSeeOther)
	return true
}

func (a *api) flowFailed(w http.ResponseWriter, r *http.Request, problem string, f flow) {
	if f.Link != uuid.Nil {
		a.backToAccounts(w, r, f, problem)
		return
	}
	if a.backToSignIn(w, r, problem, f.Redirect) {
		return
	}
	httpx.WriteProblem(w, http.StatusBadRequest, "login_failed", "the provider did not confirm your identity; try again")
}

var providerClient = &http.Client{Timeout: 10 * time.Second}

// fetchProfile redeems the code and asks who it belongs to. The provider token
// is used once and thrown away.
func (a *api) fetchProfile(ctx context.Context, name string, p providerConfig, code, verifier string) (profile, error) {
	if code == "" {
		return profile{}, errors.New("no code")
	}
	exchange := providerClient
	if name == modrinth {
		exchange = &http.Client{Timeout: providerClient.Timeout, Transport: secretHeader(p.ClientSecret)}
	}
	ctx, cancel := context.WithTimeout(context.WithValue(ctx, oauth2.HTTPClient, exchange), 15*time.Second)
	defer cancel()
	token, err := a.oauthConfig(name, p).Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		// The full error carries the response body, which is not ours to log.
		if re, ok := errors.AsType[*oauth2.RetrieveError](err); ok {
			return profile{}, fmt.Errorf("exchange code: status %d %q", re.Response.StatusCode, re.ErrorCode)
		}
		return profile{}, errors.New("exchange code: provider unreachable or answered nonsense")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.UserURL, nil)
	if err != nil {
		return profile{}, fmt.Errorf("user request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	res, err := providerClient.Do(req)
	if err != nil {
		return profile{}, fmt.Errorf("fetch user: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return profile{}, fmt.Errorf("fetch user: status %d", res.StatusCode)
	}
	var u struct {
		ID         json.RawMessage `json:"id"`  // a number at GitHub and GitLab, a string at Discord
		Subject    string          `json:"sub"` // OpenID Connect
		Login      string          `json:"login"`
		Username   string          `json:"username"`
		Name       string          `json:"name"`
		GlobalName string          `json:"global_name"`
		AvatarURL  string          `json:"avatar_url"`
		Avatar     string          `json:"avatar"`
		Email      string          `json:"email"`
		// How each of them says that the address is confirmed: Discord, Google, GitLab.
		Verified      bool   `json:"verified"`
		EmailVerified bool   `json:"email_verified"`
		ConfirmedAt   string `json:"confirmed_at"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&u); err != nil {
		return profile{}, fmt.Errorf("decode user: %w", err)
	}
	prof := profile{id: strings.Trim(string(u.ID), `"`), username: cmp.Or(u.Login, u.Username), name: u.Name, avatar: u.AvatarURL}
	switch {
	case providerDefaults[name].realNames:
		prof = profile{id: u.Subject}
	case name == "discord":
		prof.username, prof.name, prof.avatar = u.Username, u.GlobalName, ""
		if u.Avatar != "" {
			prof.avatar = "https://cdn.discordapp.com/avatars/" + url.PathEscape(prof.id) + "/" + url.PathEscape(u.Avatar) + ".png?size=256"
		}
	}
	if prof.id == "" || prof.id == "null" || prof.id == "0" {
		return profile{}, errors.New("provider returned no user id")
	}
	switch {
	case name == "github":
		if prof.email, err = githubEmail(ctx, p.UserURL, token.AccessToken); err != nil {
			slog.WarnContext(ctx, "no email address", "provider", name, "error", err) // signing in works without
		}
	case name == "microsoft":
		prof.email = microsoftEmail(token.Extra("id_token"))
	case name == "discord" && u.Verified, (name == "google" || name == modrinth) && u.EmailVerified, name == "gitlab" && u.ConfirmedAt != "":
		prof.email = u.Email
	}
	prof.email = cleanEmail(prof.email)
	return prof, nil
}

// cleanUsername keeps A-Z, a-z, 0-9, "_" and "-"; "deleted-" is reserved.
func cleanUsername(s string) string {
	s = strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return -1
	}, s)
	if low := strings.ToLower(s); len(s) < 3 || strings.HasPrefix(low, "deleted-") || slices.Contains(reservedNames, low) {
		s = "user-" + s
	}
	return s[:min(len(s), 32)]
}

// unsafeInName finds what could disguise a name: control characters, and those that
// turn the direction of the text around it.
func unsafeInName(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }

func cleanName(s string) string {
	r := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if unsafeInName(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))))
	return string(r[:min(len(r), 64)])
}

// findOrCreate matches accounts by provider id only, never by name, so nobody
// can take over an account by registering its name elsewhere.
func (a *api) findOrCreate(ctx context.Context, provider string, p profile) (id uuid.UUID, created bool, err error) {
	errRace := errors.New("account created concurrently")
	for range 2 {
		err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
			// An address that could not be asked for this time stays as it was.
			err := tx.QueryRow(ctx, `UPDATE oauth_accounts SET email = coalesce(nullif($3, ''), email)
				WHERE provider = $1 AND provider_user_id = $2 RETURNING user_id`, provider, p.id, p.email).Scan(&id)
			created = errors.Is(err, pgx.ErrNoRows)
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if id, err = uuid.NewV7(); err != nil {
				return err
			}
			base := cleanUsername(p.username)
			username := base
			if p.username == "" {
				base = "player"
				username = base + "-" + strings.ToLower(uuid.NewString()[:6])
			}
			for attempt := 0; ; attempt++ {
				tag, err := tx.Exec(ctx, `INSERT INTO users (id, username, display_name)
					SELECT $1, $2, $3 WHERE NOT EXISTS (SELECT 1 FROM former_names WHERE name = lower($2) AND held_until > now())
					ON CONFLICT ((lower(username))) DO NOTHING`,
					id, username, cleanName(p.name))
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 1 {
					break
				}
				if attempt == 5 {
					return errors.New("no free username")
				}
				username = base[:min(len(base), 25)] + "-" + strings.ToLower(uuid.NewString()[:6])
			}
			tag, err := tx.Exec(ctx, `INSERT INTO oauth_accounts (provider, provider_user_id, user_id, email)
				VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, provider, p.id, id, p.email)
			if err == nil && tag.RowsAffected() == 0 {
				return errRace
			}
			return err
		})
		if !errors.Is(err, errRace) {
			break
		}
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("find or create user: %w", err)
	}
	return id, created, nil
}

package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// The launcher signs in with the browser: the site asks who is signed in there, hands the
// launcher a code through an address on the same computer, and the launcher trades it for
// an API token and, if it asked for that, a session for the pages of the site it shows. The
// code is worthless without the secret behind the challenge (PKCE).

const (
	launcherPurpose = "launcher"
	launcherCodeTTL = 2 * time.Minute
)

var (
	launcherScopes   = []string{auth.ScopeProfileRead, auth.ScopeSkinWrite, auth.ScopePlayerWrite}
	challengePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	launcherSystems  = []string{"Windows", "Linux", "macOS"}
)

type launcherGrant struct {
	User      uuid.UUID
	Challenge string
	Site      bool // also a session
	Until     time.Time
}

func (a *api) launcherCode(g launcherGrant) (string, error) {
	plain, err := json.Marshal(g)
	if err != nil {
		return "", err
	}
	sealed, err := a.seal(plain, launcherPurpose)
	return base64.RawURLEncoding.EncodeToString(sealed), err
}

func (a *api) allowLauncher(w http.ResponseWriter, r *http.Request) {
	in, ok := httpx.DecodeJSON[struct {
		Challenge string `json:"challenge"`
		Site      bool   `json:"site"`
	}](w, r)
	if !ok {
		return
	}
	if !challengePattern.MatchString(in.Challenge) {
		invalid(w, "invalid_challenge", "challenge must be a SHA-256 in base64url")
		return
	}
	code, err := a.launcherCode(launcherGrant{caller(r).UserID, in.Challenge, in.Site, time.Now().Add(launcherCodeTTL)})
	if err != nil {
		internalError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"code": code})
}

func (a *api) launcherToken(w http.ResponseWriter, r *http.Request) {
	in, ok := httpx.DecodeJSON[struct {
		Code     string `json:"code"`
		Verifier string `json:"verifier"`
		System   string `json:"system"`
	}](w, r)
	if !ok {
		return
	}
	var g launcherGrant
	sealed, err := base64.RawURLEncoding.DecodeString(in.Code)
	if err == nil {
		sealed, err = a.open(sealed, launcherPurpose)
	}
	if err == nil {
		err = json.Unmarshal(sealed, &g)
	}
	sum := sha256.Sum256([]byte(in.Verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	if err != nil || time.Now().After(g.Until) || subtle.ConstantTimeCompare([]byte(challenge), []byte(g.Challenge)) != 1 {
		invalid(w, "invalid_code", "this sign-in is unknown or has expired")
		return
	}
	if !slices.Contains(launcherSystems, in.System) {
		invalid(w, "invalid_system", "system must be one of "+strings.Join(launcherSystems, ", "))
		return
	}
	name := "ModKitsu Launcher on " + in.System
	_, secret, err := a.newToken(r.Context(), g.User, name, launcherScopes, maxTokenDays)
	if err != nil {
		tokenProblem(w, r, err)
		return
	}
	if g.Site {
		if err := a.newSession(r.Context(), w, g.User, name); err != nil {
			internalError(w, r, err)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]string{"token": secret})
}

// endLauncherToken lets a token end itself, whatever it was made for, and the session that came with it.
func (a *api) endLauncherToken(w http.ResponseWriter, r *http.Request) {
	secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !caller(r).Token {
		invalid(w, "no_token", "this ends the token it is called with")
		return
	}
	if r.ContentLength != 0 {
		in, ok := httpx.DecodeJSON[struct {
			Session string `json:"session"`
		}](w, r)
		if !ok {
			return
		}
		if _, err := a.pool.Exec(r.Context(), "DELETE FROM sessions WHERE token_hash = $1 AND user_id = $2", digest(in.Session), caller(r).UserID); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if _, err := a.pool.Exec(r.Context(), "DELETE FROM api_tokens WHERE token_hash = $1", digest(secret)); err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

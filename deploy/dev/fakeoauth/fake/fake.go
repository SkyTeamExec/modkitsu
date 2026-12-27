// Package fake is a throwaway sign-in provider shaped like the real ones.
// It signs anyone in as whoever they claim to be: tests and local compose only.
package fake

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"hash/fnv"
	"html/template"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

// Credentials every client must use.
const (
	ClientID     = "fake-client"
	ClientSecret = "fake-secret"
)

type grant struct{ login, challenge, redirect, scope string }

var form = template.Must(template.New("").Parse(`<!doctype html><html lang="en"><title>Fake sign-in</title>
<form>{{range $k, $v := .}}<input type="hidden" name="{{$k}}" value="{{index $v 0}}">{{end}}
<label>Sign in as <input name="login" required></label> <button>Continue</button>
<button name="cancel" value="1" formnovalidate>Cancel</button></form>`))

// Handler serves /authorize, /token, /<provider>/user, a picture, Steam's OpenID under
// /steam/openid/login with its Web API at /steam/user, and what is copied from Modrinth.
func Handler() http.Handler {
	var mu sync.Mutex
	codes, tokens := map[string]grant{}, map[string]string{}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("client_id") != ClientID || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
			http.Error(w, "bad authorization request", http.StatusBadRequest)
			return
		}
		if q.Get("login") == "" && q.Get("cancel") == "" {
			_ = form.Execute(w, map[string][]string(q))
			return
		}
		to, err := url.Parse(q.Get("redirect_uri"))
		if err != nil {
			http.Error(w, "bad redirect_uri", http.StatusBadRequest)
			return
		}
		if q.Get("cancel") != "" {
			to.RawQuery = url.Values{"error": {"access_denied"}, "state": {q.Get("state")}}.Encode()
			http.Redirect(w, r, to.String(), http.StatusFound)
			return
		}
		code := rand.Text()
		mu.Lock()
		codes[code] = grant{q.Get("login"), q.Get("code_challenge"), q.Get("redirect_uri"), q.Get("scope")}
		mu.Unlock()
		to.RawQuery = url.Values{"code": {code}, "state": {q.Get("state")}}.Encode()
		http.Redirect(w, r, to.String(), http.StatusFound)
	})

	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		g, ok := codes[r.PostFormValue("code")]
		delete(codes, r.PostFormValue("code")) // single use
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if !ok || r.PostFormValue("client_id") != ClientID || r.PostFormValue("client_secret") != ClientSecret ||
			r.PostFormValue("redirect_uri") != g.redirect ||
			// Modrinth reads the secret from the header alone.
			(strings.Contains(g.scope, "USER_READ") && r.Header.Get("Authorization") != ClientSecret) || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		token := rand.Text()
		tokens[token] = g.login
		writeJSON(w, map[string]string{"access_token": token, "token_type": "bearer"})
	})

	user := func(build func(id, login string) any) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			login, ok := tokens[trimBearer(r.Header.Get("Authorization"))]
			mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			h := fnv.New32a()
			_, _ = h.Write([]byte(login))
			writeJSON(w, build(strconv.FormatUint(uint64(h.Sum32()), 10), login))
		}
	}
	real := user(func(id, login string) any {
		return map[string]any{"sub": id, "name": login, "email": login + "@example.test", "email_verified": true, "picture": "https://example.test/a.png"}
	})
	mux.HandleFunc("GET /modrinth/user", user(func(id, login string) any {
		return map[string]any{"id": "mr" + id, "username": login, "name": nil, "avatar_url": nil, "email": login + "@example.test", "email_verified": true}
	}))
	mux.HandleFunc("GET /google/user", real)
	mux.HandleFunc("GET /microsoft/user", real)
	mux.HandleFunc("GET /gitlab/user", user(func(id, login string) any {
		n, _ := strconv.Atoi(id)
		return map[string]any{"id": n, "username": login, "name": login, "avatar_url": nil, "email": login + "@example.test", "confirmed_at": "2026-01-01"}
	}))
	picture := func(w http.ResponseWriter, _ *http.Request) {
		img := image.NewGray(image.Rect(0, 0, 300, 300))
		for i := range img.Pix {
			img.Pix[i] = uint8(i / 300)
		}
		w.Header().Set("Content-Type", "image/png")
		_ = png.Encode(w, img)
	}
	mux.HandleFunc("GET /picture.png", picture)
	steamRoutes(mux)
	modrinthRoutes(mux, picture)
	mux.HandleFunc("GET /github/user", func(w http.ResponseWriter, r *http.Request) {
		user(func(id, login string) any {
			n, _ := strconv.Atoi(id)
			return map[string]any{"id": n, "login": login, "name": login, "avatar_url": "http://" + r.Host + "/picture.png"}
		})(w, r)
	})
	mux.HandleFunc("GET /github/user/emails", user(func(_, login string) any {
		return []map[string]any{{"email": "old@example.test", "primary": false, "verified": true},
			{"email": login + "@example.test", "primary": true, "verified": true}}
	}))
	mux.HandleFunc("GET /discord/user", user(func(id, login string) any {
		return map[string]any{"id": id, "username": login, "global_name": login, "avatar": nil, "email": login + "@example.test", "verified": login != "unconfirmed"}
	}))
	return mux
}

func trimBearer(h string) string {
	if len(h) > 7 {
		return h[7:]
	}
	return ""
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

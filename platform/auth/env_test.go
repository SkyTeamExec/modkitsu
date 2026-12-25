package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/auth"
)

type introspect func(auth.Credential) (auth.Principal, error)

func (f introspect) Introspect(_ context.Context, c auth.Credential) (auth.Principal, error) {
	return f(c)
}

func TestOptional(t *testing.T) {
	id := uuid.New()
	m := &auth.Middleware{Introspector: introspect(func(c auth.Credential) (auth.Principal, error) {
		switch c.Session + c.Token {
		case "ok", "scoped":
			return auth.Principal{UserID: id, Role: auth.RoleUser, Scopes: []string{"project:read"}}, nil
		case "unscoped":
			return auth.Principal{UserID: id, Role: auth.RoleUser}, nil
		case "pending":
			return auth.Principal{MFAPending: true}, nil
		}
		return auth.Principal{}, auth.ErrUnauthenticated
	})}
	h := m.Optional(auth.ScopeProjectRead, func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.From(r.Context()); ok {
			w.WriteHeader(http.StatusAccepted)
		}
	})
	for name, c := range map[string]struct {
		session, token string
		want           int
	}{
		"anonymous": {want: 200}, "session": {session: "ok", want: 202}, "bad session": {session: "x", want: 200},
		"mfa pending": {session: "pending", want: 200}, "token": {token: "scoped", want: 202}, "token without scope": {token: "unscoped", want: 200},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		if c.session != "" {
			r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: c.session})
		}
		if c.token != "" {
			r.Header.Set("Authorization", "Bearer "+c.token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s = %d, want %d", name, w.Code, c.want)
		}
	}
}

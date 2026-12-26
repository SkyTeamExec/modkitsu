package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Steam has no OAuth: it speaks OpenID 2.0, where the browser brings back a signed
// answer that only Steam itself can check.
const (
	steam      = "steam"
	openIDSpec = "http://specs.openid.net/auth/2.0"
)

var steamID = regexp.MustCompile(`^[0-9]{17}$`)

// returnTo carries the state, which binds the answer to the browser that asked.
func (a *api) returnTo(state string) string {
	return a.PublicURL + "/v1/auth/" + steam + "/callback?" + url.Values{"state": {state}}.Encode()
}

func (a *api) steamURL(p providerConfig, state string) string {
	return p.AuthURL + "?" + url.Values{
		"openid.ns":         {openIDSpec},
		"openid.mode":       {"checkid_setup"},
		"openid.return_to":  {a.returnTo(state)},
		"openid.realm":      {a.PublicURL + "/"},
		"openid.identity":   {openIDSpec + "/identifier_select"},
		"openid.claimed_id": {openIDSpec + "/identifier_select"},
	}.Encode()
}

// steamProfile checks the answer in q and asks Steam for the name and picture.
func (a *api) steamProfile(ctx context.Context, p providerConfig, q url.Values, state string) (profile, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	check := url.Values{}
	for key, values := range q {
		if !strings.HasPrefix(key, "openid.") {
			continue
		}
		// Of two values, Steam could check one and we read the other.
		if len(values) != 1 {
			return profile{}, errors.New("a repeated parameter")
		}
		check[key] = values
	}
	signed := strings.Split(q.Get("openid.signed"), ",")
	for _, field := range []string{"op_endpoint", "claimed_id", "return_to", "response_nonce"} {
		if !slices.Contains(signed, field) {
			return profile{}, fmt.Errorf("%s is not signed", field)
		}
	}
	id, ours := strings.CutPrefix(q.Get("openid.claimed_id"), strings.TrimSuffix(p.AuthURL, "login")+"id/")
	switch {
	case q.Get("openid.mode") != "id_res", q.Get("openid.op_endpoint") != p.AuthURL,
		q.Get("openid.return_to") != a.returnTo(state), !ours, !steamID.MatchString(id):
		return profile{}, errors.New("not an answer to us")
	}
	check.Set("openid.mode", "check_authentication")
	answer, err := steamDo(ctx, http.MethodPost, p.TokenURL, check)
	if err != nil {
		return profile{}, fmt.Errorf("check answer: %w", err)
	}
	if !slices.Contains(strings.Split(string(answer), "\n"), "is_valid:true") {
		return profile{}, errors.New("steam did not confirm the answer")
	}

	raw, err := steamDo(ctx, http.MethodGet, p.UserURL+"?"+url.Values{"key": {p.ClientSecret}, "steamids": {id}}.Encode(), nil)
	if err != nil {
		return profile{}, fmt.Errorf("fetch user: %w", err)
	}
	var u struct {
		Response struct {
			Players []struct {
				Name   string `json:"personaname"`
				Avatar string `json:"avatarfull"`
			} `json:"players"`
		} `json:"response"`
	}
	if err := json.Unmarshal(raw, &u); err != nil || len(u.Response.Players) != 1 {
		return profile{}, errors.New("steam does not know this player")
	}
	player := u.Response.Players[0]
	return profile{id: id, username: player.Name, name: player.Name, avatar: player.Avatar}, nil
}

// steamDo keeps the address out of its errors: it contains the key.
func steamDo(ctx context.Context, method, address string, form url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errors.New("bad address")
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := providerClient.Do(req)
	if err != nil {
		return nil, errors.New("steam is not reachable")
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

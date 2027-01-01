package main

// What players see: the list of public servers, and the page behind an invitation. A private
// server has a page too, for whoever has its code, but only members may join it.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/picture"
)

// shortcut: the list has no second page; add one once this many servers are public at a time.
const mostListed = 200

// about is what the owner tells others.
type about struct {
	Public      bool     `json:"public"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Address     string   `json:"address"`
	Discord     string   `json:"discord"`
	Website     string   `json:"website"`
	Links       []string `json:"links"`
}

type playable struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	about
	Hidden      bool       `json:"hidden"`
	OwnerID     uuid.UUID  `json:"owner_id" db:"owner_id"`
	Icon        string     `json:"icon"` // a path on this host, or empty
	Banner      string     `json:"banner"`
	Loader      string     `json:"loader"`
	GameVersion string     `json:"game_version"`
	OnlineMode  bool       `json:"online_mode"`
	Relay       bool       `json:"relay"`
	Running     bool       `json:"running"`
	Players     int        `json:"players"`
	Most        int        `json:"players_most" db:"players_most"`
	Names       []string   `json:"player_names" db:"player_names"`
	Since       *time.Time `json:"since"`
	Country     string     `json:"country"`
	Location    string     `json:"location"`
	MayJoin     bool       `json:"may_join" db:"-"`
	Asked       string     `json:"asked" db:"-"`
	NodeID      uuid.UUID  `json:"-"`
	// Files: its scripts and settings come to players with its mods.
	Files bool `json:"client_files"`
}

// $1 are the nodes that are connected.
const playableQuery = `SELECT s.id, s.code, s.public, coalesce(nullif(s.title, ''), s.name) AS title, s.description, s.address, s.discord, s.website, s.links,
	s.hidden, s.owner_id, s.loader, s.game_version, s.online_mode, s.relay, x.running, s.node_id, n.country, n.location,
	CASE WHEN x.running THEN s.players ELSE 0 END AS players, CASE WHEN x.running THEN s.players_most ELSE 0 END AS players_most,
	CASE WHEN x.running THEN s.player_names ELSE '{}' END AS player_names, CASE WHEN x.running THEN s.since END AS since, s.share_files AS files,
	coalesce((SELECT '/v1/play/' || s.code || '/pictures/icon?v=' || version FROM server_pictures WHERE server_id = s.id AND kind = 'icon'), '') AS icon,
	coalesce((SELECT '/v1/play/' || s.code || '/pictures/banner?v=' || version FROM server_pictures WHERE server_id = s.id AND kind = 'banner'), '') AS banner
	FROM servers s JOIN nodes n ON n.id = s.node_id CROSS JOIN LATERAL (SELECT s.status = 'running' AND n.id = ANY($1) AS running) x `

func (a *api) listPlayable(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	q := r.URL.Query()
	search, accounts := q.Get("q"), q.Get("accounts")
	if !text(search, 0, 100) || !slices.Contains([]string{"", "any", "microsoft"}, accounts) {
		return httpx.Invalid("invalid_filter", `q is at most 100 characters, accounts is "any" or "microsoft"`)
	}
	rows, _ := a.pool.Query(r.Context(), playableQuery+`WHERE s.public AND NOT s.hidden AND x.running
		AND ($2 = '' OR strpos(lower(s.title || ' ' || s.description), lower($2)) > 0)
		AND ($3 = '' OR s.online_mode = ($3 = 'microsoft')) ORDER BY s.players DESC, s.id LIMIT $4`, a.hub.connected(), search, accounts, mostListed)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[playable])
	if err != nil {
		return err
	}
	for i := range items {
		items[i].MayJoin = true
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": append([]playable{}, items...), "next_cursor": nil})
	return nil
}

// playableBy is the server of the code in the path, as whoever asks may see it.
func (a *api) playableBy(r *http.Request) (p playable, err error) {
	if err := a.open(r); err != nil {
		return p, err
	}
	rows, _ := a.pool.Query(r.Context(), playableQuery+"WHERE s.code = $2", a.hub.connected(), r.PathValue("code"))
	p, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[playable])
	if errors.Is(err, pgx.ErrNoRows) {
		return p, httpx.ErrNotFound
	}
	if err != nil {
		return p, err
	}
	p.MayJoin, err = a.mayJoin(r.Context(), gameServer{ID: p.ID, NodeID: p.NodeID, OwnerID: p.OwnerID}, caller(r).UserID)
	if !p.MayJoin || p.Relay {
		p.Address = "" // only for those who may use it
	}
	if err == nil && !p.MayJoin {
		p.Asked, err = a.asked(r.Context(), p.ID, p.NodeID, caller(r).UserID)
	}
	return p, err
}

// mayJoin: everybody a public server, only its people a private one.
func (a *api) mayJoin(ctx context.Context, s gameServer, user uuid.UUID) (bool, error) {
	var public bool
	if err := a.pool.QueryRow(ctx, "SELECT public AND NOT hidden FROM servers WHERE id = $1", s.ID).Scan(&public); err != nil || public {
		return public, err
	}
	have, err := a.permissions(ctx, s, user)
	return slices.Contains(have, permJoin), err
}

func (a *api) getPlayable(w http.ResponseWriter, r *http.Request) error {
	p, err := a.playableBy(r)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

// getPage is the same for those who take care of the server, with what others are not shown.
func (a *api) getPage(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, "")
	if err != nil {
		return err
	}
	return a.writePage(w, r, s)
}

func (a *api) writePage(w http.ResponseWriter, r *http.Request, s gameServer) error {
	rows, _ := a.pool.Query(r.Context(), playableQuery+"WHERE s.id = $2", a.hub.connected(), s.ID)
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[playable])
	if err != nil {
		return err
	}
	p.MayJoin = slices.Contains(s.Permissions, permJoin) || p.Public && !p.Hidden
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

var discordInvite = regexp.MustCompile(`^https://(discord\.gg|discord\.com/invite)/[A-Za-z0-9-]{2,100}$`)

func webAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.User == nil && hostPattern.MatchString(u.Host) && text(s, 1, 300) &&
		!strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' })
}

func (p *about) check(relay bool) error {
	p.Title, p.Description = strings.TrimSpace(p.Title), strings.TrimSpace(p.Description)
	p.Discord, p.Website = strings.TrimSpace(p.Discord), strings.TrimSpace(p.Website)
	if p.Links == nil {
		p.Links = []string{}
	}
	switch {
	case !text(p.Title, 0, 80) || p.Public && p.Title == "":
		return httpx.Invalid("invalid_title", "a public server needs a title of at most 80 characters")
	case !text(p.Description, 0, 2000) || p.Public && p.Description == "":
		return httpx.Invalid("invalid_description", "a public server needs a description of at most 2000 characters")
	case p.Discord != "" && !discordInvite.MatchString(p.Discord):
		return httpx.Invalid("invalid_discord", "the Discord link looks like https://discord.gg/name")
	case p.Website != "" && !webAddress(p.Website):
		return httpx.Invalid("invalid_website", "the website starts with https://")
	case len(p.Links) > 5 || slices.ContainsFunc(p.Links, func(l string) bool { return !webAddress(l) }):
		return httpx.Invalid("invalid_links", "at most 5 links, each of which starts with https://")
	}
	if p.Address != "" {
		address, ok := normalize(p.Address)
		if !ok {
			return httpx.Invalid("invalid_address", "address must be a domain name or a public IP, with an optional port")
		}
		p.Address = address
	} else if p.Public && !relay {
		return httpx.Invalid("address_required", "turn on the relay, or say at which address players join")
	}
	return nil
}

func (a *api) putPage(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permStartup)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[about](w, r)
	if !ok {
		return nil
	}
	if err := in.check(s.Relay); err != nil {
		return err
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `UPDATE servers SET public = $2, title = $3, description = $4, address = $5, discord = $6, website = $7, links = $8
			WHERE id = $1`, s.ID, in.Public, in.Title, in.Description, in.Address, in.Discord, in.Website, in.Links); err != nil {
			return err
		}
		return audit(r.Context(), tx, caller(r).UserID, "server.page", s.ID, map[string]any{"public": in.Public})
	})
	if err != nil {
		return err
	}
	a.tellPlayers(r.Context(), s.ID)
	return a.writePage(w, r, s)
}

// recodePage makes a new invitation; the one before leads nowhere any more.
func (a *api) recodePage(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permStartup)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), "UPDATE servers SET code = DEFAULT WHERE id = $1", s.ID); err != nil {
			return err
		}
		return audit(r.Context(), tx, caller(r).UserID, "server.code", s.ID, nil)
	})
	if err != nil {
		return err
	}
	return a.writePage(w, r, s)
}

var pictureSizes = map[string][2]int{"icon": {256, 256}, "banner": {1280, 360}}

func (a *api) putPicture(w http.ResponseWriter, r *http.Request) error {
	s, size, err := a.pictured(r)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, picture.MaxBytes))
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return &httpx.Error{Status: http.StatusRequestEntityTooLarge, Code: "body_too_large", Detail: "the picture may have at most 1 MiB"}
	}
	if err != nil {
		return httpx.Invalid("invalid_image", "could not read the picture")
	}
	jpeg, err := picture.Cover(raw, size[0], size[1])
	if err != nil {
		return httpx.Invalid("invalid_image", "the picture must be a PNG, JPEG or GIF of at most 4 megapixels")
	}
	sum := sha256.Sum256(jpeg)
	if _, err := a.pool.Exec(r.Context(), `INSERT INTO server_pictures (server_id, kind, version, jpeg) VALUES ($1, $2, $3, $4)
		ON CONFLICT (server_id, kind) DO UPDATE SET version = excluded.version, jpeg = excluded.jpeg`,
		s.ID, r.PathValue("kind"), hex.EncodeToString(sum[:6]), jpeg); err != nil {
		return err
	}
	a.tellPlayers(r.Context(), s.ID)
	return a.writePage(w, r, s)
}

func (a *api) deletePicture(w http.ResponseWriter, r *http.Request) error {
	s, _, err := a.pictured(r)
	if err != nil {
		return err
	}
	if _, err := a.pool.Exec(r.Context(), "DELETE FROM server_pictures WHERE server_id = $1 AND kind = $2", s.ID, r.PathValue("kind")); err != nil {
		return err
	}
	a.tellPlayers(r.Context(), s.ID)
	return a.writePage(w, r, s)
}

func (a *api) pictured(r *http.Request) (s gameServer, size [2]int, err error) {
	size, ok := pictureSizes[r.PathValue("kind")]
	if !ok {
		return s, size, httpx.ErrNotFound
	}
	s, err = a.myServer(r, permStartup)
	return s, size, err
}

func (a *api) getPicture(w http.ResponseWriter, r *http.Request) error {
	var jpeg []byte
	err := a.pool.QueryRow(r.Context(), "SELECT jpeg FROM server_pictures p JOIN servers s ON s.id = p.server_id WHERE s.code = $1 AND p.kind = $2",
		r.PathValue("code"), r.PathValue("kind")).Scan(&jpeg)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	// Without the version in it, the address may show another picture tomorrow.
	cache := "no-cache"
	if r.URL.Query().Has("v") {
		cache = "public, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, err = w.Write(jpeg)
	return err
}

// hideServer takes a server off the public list, or lets it back.
func (a *api) hideServer(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		Hidden *bool `json:"hidden"`
	}](w, r)
	if !ok {
		return nil
	}
	if in.Hidden == nil {
		return httpx.Invalid("invalid_hidden", "hidden is true or false")
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), "UPDATE servers SET hidden = $2 WHERE id = $1", id, *in.Hidden)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return audit(r.Context(), tx, caller(r).UserID, "server.hide", id, in)
	})
	if err != nil {
		return err
	}
	a.tellPlayers(r.Context(), id)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// tellPlayers says that the page of a server changed, and with it maybe the list.
func (a *api) tellPlayers(ctx context.Context, server uuid.UUID) {
	event.Tell(ctx, "server."+server.String(), nil)
	event.Tell(ctx, event.LiveServers, nil)
	event.Changed(ctx, a.viewers(ctx, server)...)
}

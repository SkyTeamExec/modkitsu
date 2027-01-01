package main

import (
	"crypto/rand"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	maxShared      = 50 // instances one account shares at a time
	maxSharedItems = 500
	maxOptions     = 64 << 10 // bytes of options.txt
)

// Without the letters and digits that are read for one another.
const codeLetters = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

type sharedItem struct {
	Kind    string `json:"kind"`
	Source  string `json:"source"`
	Project string `json:"project"`
	Release string `json:"release"`
	Title   string `json:"title"`
	On      bool   `json:"on"`
}

type sharedContent struct {
	Items []sharedItem `json:"items"`
	// Files of the person's own that no site has: they are named, not carried.
	Missing []string `json:"missing"`
}

type sharedInstance struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Game      string    `json:"game"`
	Loader    string    `json:"loader"`
	Revision  int       `json:"revision"`
	UpdatedAt time.Time `json:"updated_at"`
}

const sharedColumns = "id, code, name, game, loader, revision, updated_at"

type sharedInput struct {
	Name    string `json:"name"`
	Game    string `json:"game"`
	Loader  string `json:"loader"`
	Options string `json:"options"`
	sharedContent
}

var (
	siteID      = regexp.MustCompile(`^[\w+-][\w.+-]{0,99}$`)
	gameVersion = regexp.MustCompile(`^[\w. -]{1,40}$`)
)

// words is whether it is one line of at most so many characters that says something.
func words(s string, most int) bool {
	n := utf8.RuneCountInString(s)
	return n > 0 && n <= most && !strings.ContainsFunc(s, unicode.IsControl)
}

func (in *sharedInput) check() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Options = strings.ReplaceAll(in.Options, "\x00", "")
	bad := !words(in.Name, 80) || !gameVersion.MatchString(in.Game) ||
		!slices.Contains([]string{"vanilla", "fabric", "quilt", "neoforge", "forge"}, in.Loader) ||
		len(in.Options) > maxOptions || len(in.Items) > maxSharedItems || len(in.Missing) > maxSharedItems
	for _, i := range in.Items {
		bad = bad || !slices.Contains([]string{"mod", "resourcepack", "shader"}, i.Kind) ||
			!slices.Contains([]string{"modkitsu", "modrinth", "curseforge"}, i.Source) ||
			!siteID.MatchString(i.Project) || !siteID.MatchString(i.Release) || !words(i.Title, 200)
	}
	for _, name := range in.Missing {
		bad = bad || !words(name, 200)
	}
	if bad {
		return httpx.Invalid("invalid_instance", "this instance cannot be shared as it is")
	}
	// Never null for whoever reads it.
	in.Items = append([]sharedItem{}, in.Items...)
	in.Missing = append([]string{}, in.Missing...)
	return nil
}

func newCode() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // it cannot fail
	for i := range b {
		// shortcut: the first letters come a little more often; 31^8 codes leave room enough.
		b[i] = codeLetters[int(b[i])%len(codeLetters)]
	}
	return string(b)
}

func (a *api) shareInstance(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[sharedInput](w, r)
	if !ok {
		return nil
	}
	if err := in.check(); err != nil {
		return err
	}
	me := caller(r).UserID
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	var out sharedInstance
	err = a.keep(r.Context(), me, func(tx pgx.Tx) error {
		ctx := r.Context()
		var have int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM shared_instances WHERE owner_id = $1", me).Scan(&have); err != nil {
			return err
		}
		if have >= maxShared {
			return httpx.Conflict("too_many_instances", "you share 50 instances already; delete one of them first")
		}
		rows, _ := tx.Query(ctx, "INSERT INTO shared_instances (id, owner_id, code, name, game, loader, content, options) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING "+sharedColumns,
			id, me, newCode(), in.Name, in.Game, in.Loader, in.sharedContent, in.Options)
		var err error
		out, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[sharedInstance])
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (a *api) changeShared(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[sharedInput](w, r)
	if !ok {
		return nil
	}
	if err := in.check(); err != nil {
		return err
	}
	rows, _ := a.pool.Query(r.Context(), "UPDATE shared_instances SET name = $3, game = $4, loader = $5, content = $6, options = $7, revision = revision + 1, updated_at = now() WHERE id = $1 AND owner_id = $2 RETURNING "+sharedColumns,
		id, caller(r).UserID, in.Name, in.Game, in.Loader, in.sharedContent, in.Options)
	out, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[sharedInstance])
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	} else if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// readShared is for whoever has the code.
func (a *api) readShared(w http.ResponseWriter, r *http.Request) error {
	var owner uuid.UUID
	var out struct {
		sharedInstance
		sharedContent
		Options string `json:"options"`
		Mine    bool   `json:"mine"`
	}
	var content sharedContent
	err := a.pool.QueryRow(r.Context(), "SELECT "+sharedColumns+", content, options, owner_id FROM shared_instances WHERE code = $1", strings.ToUpper(r.PathValue("code"))).
		Scan(&out.ID, &out.Code, &out.Name, &out.Game, &out.Loader, &out.Revision, &out.UpdatedAt, &content, &out.Options, &owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	} else if err != nil {
		return err
	}
	out.sharedContent, out.Mine = content, owner == caller(r).UserID
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) myShared(w http.ResponseWriter, r *http.Request) error {
	rows, _ := a.pool.Query(r.Context(), "SELECT "+sharedColumns+" FROM shared_instances WHERE owner_id = $1 ORDER BY updated_at DESC, id", caller(r).UserID)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[sharedInstance])
	if err != nil {
		return err
	}
	page(w, items, maxShared, nil)
	return nil
}

func (a *api) unshare(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	done, err := a.pool.Exec(r.Context(), "DELETE FROM shared_instances WHERE id = $1 AND owner_id = $2", id, caller(r).UserID)
	if err != nil {
		return err
	}
	if done.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

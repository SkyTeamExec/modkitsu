package main

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/visitor"
)

var (
	versionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
	gamePattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)
	loaderPattern  = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
	channels       = []string{"release", "beta", "alpha"}
	sides          = []string{"client", "server", "both"}
	kinds          = []string{"required", "optional", "incompatible", "embedded"}
)

const (
	maxGameVersions = 100
	maxLoaders      = 20
	maxDependencies = 100
	newCreatorBelow = 3 // published versions; until then every version is reviewed
)

type dependency struct {
	ProjectID uuid.UUID `json:"project_id"`
	// Slug and Title are output only, and empty unless anyone may see the project.
	Slug      string     `json:"project_slug,omitempty"`
	Title     string     `json:"project_title,omitempty"`
	VersionID *uuid.UUID `json:"version_id,omitempty"`
	Kind      string     `json:"kind"`
}

type file struct {
	SHA512   string `json:"sha512"`
	Filename string `json:"filename"`
	Size     int64  `json:"size_bytes"`
	Primary  bool   `json:"is_primary"`
	Verdict  string `json:"verdict,omitempty"`
}

type version struct {
	ID           uuid.UUID    `json:"id"`
	ProjectID    uuid.UUID    `json:"project_id"`
	Number       string       `json:"version_number"`
	Channel      string       `json:"channel"`
	Side         string       `json:"side"`
	Status       string       `json:"status"`
	Changelog    string       `json:"changelog_md"`
	PublishedAt  *time.Time   `json:"published_at"`
	GameVersions []string     `json:"game_versions"`
	Loaders      []string     `json:"loaders"`
	Dependencies []dependency `json:"dependencies"`
	Files        []file       `json:"files"`
}

const versionColumns = `id, project_id, version_number, channel, side, status, changelog_md, published_at,
	ARRAY(SELECT game_version FROM version_game_versions g WHERE g.version_id = v.id ORDER BY game_version),
	ARRAY(SELECT loader FROM version_loaders l WHERE l.version_id = v.id ORDER BY loader),
	(SELECT coalesce(json_agg(json_build_object('project_id', target_project_id, 'project_slug', p.slug,
		'project_title', p.title, 'version_id', target_version_id, 'kind', kind) ORDER BY d.id), '[]') FROM version_dependencies d
		LEFT JOIN projects p ON p.id = target_project_id AND p.visibility IN ('public', 'unlisted') WHERE d.version_id = v.id),
	(SELECT coalesce(json_agg(json_build_object('sha512', sha512, 'filename', filename, 'size_bytes', size_bytes,
		'is_primary', is_primary, 'verdict', verdict) ORDER BY is_primary DESC, filename, sha512), '[]')
		FROM version_files f WHERE f.version_id = v.id)`

func loadVersions(ctx context.Context, q querier, where string, args ...any) ([]version, error) {
	rows, _ := q.Query(ctx, "SELECT "+versionColumns+" FROM versions v WHERE "+where, args...)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[version])
}

type versionInput struct {
	Number       string       `json:"version_number"`
	Channel      string       `json:"channel"`
	Side         string       `json:"side"`
	Changelog    string       `json:"changelog_md"`
	GameVersions []string     `json:"game_versions"`
	Loaders      []string     `json:"loaders"`
	Dependencies []dependency `json:"dependencies"`
}

// set sorts and deduplicates s and checks every entry.
func set(s []string, pattern *regexp.Regexp, limit int) ([]string, bool) {
	slices.Sort(s)
	s = slices.Compact(s)
	return s, len(s) > 0 && len(s) <= limit && !slices.ContainsFunc(s, func(v string) bool { return !pattern.MatchString(v) })
}

func (in *versionInput) check() error {
	var games, loaders bool
	in.GameVersions, games = set(in.GameVersions, gamePattern, maxGameVersions)
	in.Loaders, loaders = set(in.Loaders, loaderPattern, maxLoaders)
	switch {
	case !versionPattern.MatchString(in.Number):
		return httpx.Invalid("invalid_version_number", "version_number must be 1 to 64 of A-Z a-z 0-9 . _ + -")
	case !slices.Contains(channels, in.Channel):
		return httpx.Invalid("invalid_channel", "channel must be release, beta or alpha")
	case !slices.Contains(sides, in.Side):
		return httpx.Invalid("invalid_side", "side must be client, server or both")
	case len(in.Changelog) > maxMarkdown || !text(in.Changelog, 0, maxMarkdown):
		return httpx.Invalid("invalid_changelog", "changelog_md must be at most 64 KiB")
	case !games:
		return httpx.Invalid("invalid_game_versions", "name 1 to 100 game versions")
	case !loaders:
		return httpx.Invalid("invalid_loaders", "name 1 to 20 loaders")
	case len(in.Dependencies) > maxDependencies ||
		slices.ContainsFunc(in.Dependencies, func(d dependency) bool { return !slices.Contains(kinds, d.Kind) }):
		return httpx.Invalid("invalid_dependency", "at most 100 dependencies with kind required, optional, incompatible or embedded")
	}
	return nil
}

func (a *api) createVersion(w http.ResponseWriter, r *http.Request) error {
	projectID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[versionInput](w, r)
	if !ok {
		return nil
	}
	key, err := httpx.IdempotencyKey(r)
	if err != nil {
		return err
	}
	if err := in.check(); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	var v []version
	var replay bool
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		ctx, me := r.Context(), caller(r)
		if _, _, err := authorize(ctx, tx, projectID, me, uploader); err != nil {
			return err
		}
		if id, replay, err = idempotent(r, tx, key, in, id); err != nil {
			return err
		}
		if !replay {
			if err := insertVersion(ctx, tx, r, id, projectID, in); err != nil {
				return err
			}
		}
		v, err = loadVersions(ctx, tx, "id = $1", id)
		return err
	})
	switch {
	case uniqueViolation(err):
		return httpx.Conflict("version_exists", "this project already has that version_number")
	case err != nil:
		return err
	}
	status := http.StatusCreated
	if replay {
		status = http.StatusOK
	}
	httpx.WriteJSON(w, status, v[0])
	return nil
}

func insertVersion(ctx context.Context, tx pgx.Tx, r *http.Request, id, projectID uuid.UUID, in versionInput) error {
	if ok, err := known(ctx, tx, "game_version", in.GameVersions); err != nil {
		return err
	} else if !ok {
		return httpx.Invalid("invalid_game_versions", "one of these is not a game version ModKitsu knows")
	}
	if ok, err := known(ctx, tx, "loader", in.Loaders); err != nil {
		return err
	} else if !ok {
		return httpx.Invalid("invalid_loaders", "one of these is not a loader ModKitsu knows")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO versions (id, project_id, author_id, version_number, channel, side, changelog_md)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, id, projectID, caller(r).UserID, in.Number, in.Channel, in.Side, in.Changelog); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO version_game_versions (version_id, game_version) SELECT $1, unnest($2::text[])",
		id, in.GameVersions); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO version_loaders (version_id, loader) SELECT $1, unnest($2::text[])",
		id, in.Loaders); err != nil {
		return err
	}
	for _, d := range in.Dependencies {
		// Only what the caller can see may be named, or this would reveal drafts.
		var ok bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM projects p WHERE p.id = $1 AND p.id <> $3
			AND (p.visibility IN ('public', 'unlisted') OR EXISTS (SELECT 1 FROM project_team m WHERE m.project_id = p.id AND m.user_id = $4))
			AND ($2::uuid IS NULL OR EXISTS (SELECT 1 FROM versions v WHERE v.id = $2 AND v.project_id = p.id
				AND (v.status = 'published' OR EXISTS (SELECT 1 FROM project_team m WHERE m.project_id = p.id AND m.user_id = $4)))))`,
			d.ProjectID, d.VersionID, projectID, caller(r).UserID).Scan(&ok)
		if err != nil {
			return err
		}
		if !ok {
			return httpx.Invalid("invalid_dependency", "no such project or version to depend on")
		}
		depID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO version_dependencies (id, version_id, target_project_id, target_version_id, kind)
			VALUES ($1, $2, $3, $4, $5)`, depID, id, d.ProjectID, d.VersionID, d.Kind); err != nil {
			return err
		}
	}
	return nil
}

func (a *api) listVersions(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	limit, err := pageSize(r)
	if err != nil {
		return err
	}
	after := uuid.Max
	if c := r.URL.Query().Get("cursor"); c != "" {
		if after, err = uuid.Parse(c); err != nil {
			return httpx.Invalid("invalid_cursor", "cursor is not one this list returned")
		}
	}
	p, err := loadProject(r.Context(), a.pool, "id = $1", id)
	if err != nil {
		return err
	}
	role, err := memberRole(r.Context(), a.pool, id, caller(r).UserID)
	if err != nil {
		return err
	}
	if !visible(p.Visibility, role, caller(r)) {
		return httpx.ErrNotFound
	}
	// Unpublished versions are for the team and for review.
	items, err := loadVersions(r.Context(), a.pool,
		"project_id = $1 AND id < $2 AND ($3 OR status = 'published') ORDER BY id DESC LIMIT $4",
		id, after, role > 0 || staff(caller(r)), limit+1)
	if err != nil {
		return err
	}
	if role == 0 && !staff(caller(r)) {
		if err := hideDependencies(r.Context(), a.pool, items); err != nil {
			return err
		}
	}
	page(w, items, limit, func(v version) string { return v.ID.String() })
	return nil
}

// hideDependencies drops what the public may not know about: projects that are
// drafts or hidden, and the ids of unpublished versions.
func hideDependencies(ctx context.Context, q querier, items []version) error {
	var ids []uuid.UUID
	for _, v := range items {
		for _, d := range v.Dependencies {
			ids = append(ids, d.ProjectID)
			if d.VersionID != nil {
				ids = append(ids, *d.VersionID)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, _ := q.Query(ctx, `SELECT id FROM projects WHERE id = ANY($1) AND visibility IN ('public', 'unlisted')
		UNION ALL SELECT id FROM versions WHERE id = ANY($1) AND status = 'published'`, ids)
	shown, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for i := range items {
		deps := slices.DeleteFunc(items[i].Dependencies, func(d dependency) bool { return !slices.Contains(shown, d.ProjectID) })
		for j := range deps {
			if deps[j].VersionID != nil && !slices.Contains(shown, *deps[j].VersionID) {
				deps[j].VersionID = nil
			}
		}
		items[i].Dependencies = deps
	}
	return nil
}

type reviewData struct {
	ProjectID   uuid.UUID `json:"project_id"`
	VersionID   uuid.UUID `json:"version_id"`
	SubmittedBy uuid.UUID `json:"submitted_by"`
	NewCreator  bool      `json:"new_creator"`
	Files       []file    `json:"files"`
}

func (a *api) submitVersion(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var v []version
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		ctx, me := r.Context(), caller(r)
		var projectID uuid.UUID
		if err := tx.QueryRow(ctx, "SELECT project_id FROM versions WHERE id = $1", id).Scan(&projectID); isNoRows(err) {
			return httpx.ErrNotFound
		} else if err != nil {
			return err
		}
		// Project before version, the lock order of every transaction here.
		if p, _, err := authorize(ctx, tx, projectID, me, uploader); err != nil {
			return err
		} else if p.Visibility == "hidden" {
			return httpx.Conflict("project_hidden", "a hidden project cannot submit versions")
		}
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM versions WHERE id = $1 FOR UPDATE", id).Scan(&status); err != nil {
			return err
		}
		if status != "draft" {
			return httpx.Conflict("not_draft", "only a draft can be submitted")
		}
		v, err = loadVersions(ctx, tx, "id = $1", id)
		if err != nil {
			return err
		}
		if len(v[0].Files) == 0 {
			return httpx.Conflict("no_files", "upload a file first, then wait until the version lists it")
		}
		// The least experienced of the submitter and the uploaders counts, so an
		// established account cannot wave a newcomer's files past review. What Modrinth
		// serves needs no review, and does not make anybody established here.
		var published int
		var copied bool
		if err := tx.QueryRow(ctx, `SELECT min((SELECT count(*) FROM versions p WHERE p.author_id = u AND p.status = 'published' AND p.modrinth_files IS NULL)),
			coalesce((SELECT modrinth_files @> (SELECT array_agg(sha512) FROM version_files WHERE version_id = $2) FROM versions WHERE id = $2), false)
			FROM (SELECT $1::uuid AS u UNION SELECT uploader_id FROM version_files WHERE version_id = $2) t`,
			me.UserID, id).Scan(&published, &copied); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE versions SET status = 'scanning' WHERE id = $1", id); err != nil {
			return err
		}
		v[0].Status = "scanning"
		files := v[0].Files
		for i := range files {
			files[i].Verdict = ""
		}
		_, err = event.Enqueue(ctx, tx, reviewRequested, reviewData{projectID, id, me.UserID, !copied && published < newCreatorBelow, files})
		return err
	})
	if err != nil {
		return err
	}
	v, err = loadVersions(r.Context(), a.pool, "id = $1", id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, v[0])
	return nil
}

// download redirects to the public bucket, only for published versions.
func (a *api) download(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	want := r.URL.Query().Get("sha512")
	var sha, visibility string
	var projectID uuid.UUID
	err = a.pool.QueryRow(r.Context(), `SELECT f.sha512, p.visibility, p.id FROM versions v
		JOIN projects p ON p.id = v.project_id JOIN version_files f ON f.version_id = v.id
		WHERE v.id = $1 AND v.status = 'published' AND p.visibility <> 'hidden'
			AND CASE WHEN $2 = '' THEN f.is_primary ELSE f.sha512 = $2 END
			-- One bad file condemns the version.
			AND NOT EXISTS (SELECT 1 FROM version_files b WHERE b.version_id = v.id AND b.verdict = 'malicious')`,
		id, want).Scan(&sha, &visibility, &projectID)
	if isNoRows(err) {
		return httpx.ErrNotFound
	} else if err != nil {
		return err
	}
	role, err := memberRole(r.Context(), a.pool, projectID, caller(r).UserID)
	if err != nil {
		return err
	}
	if !visible(visibility, role, caller(r)) {
		return httpx.ErrNotFound
	}
	// Remembered to warn them later; the download does not depend on it.
	if user := caller(r).UserID; user != uuid.Nil {
		if _, err := a.pool.Exec(r.Context(), `INSERT INTO version_downloads (version_id, user_id)
			SELECT $1, $2 WHERE NOT EXISTS (SELECT 1 FROM deleted_users WHERE user_id = $2) ON CONFLICT DO NOTHING`, id, user); err != nil {
			slog.ErrorContext(r.Context(), "record download", "error", err)
		}
	}
	// HEAD asks about a file without downloading it.
	if r.Method == http.MethodGet {
		a.countDownload(r, projectID, id)
	}
	w.Header().Set("Cache-Control", "no-store") // a takedown must apply at once
	http.Redirect(w, r, a.filesURL+"/"+sha, http.StatusFound)
	return nil
}

type downloadData struct {
	ProjectID   uuid.UUID `json:"project_id"`
	VersionID   uuid.UUID `json:"version_id"`
	VisitorHash string    `json:"visitor_hash"`
	Country     string    `json:"country"`
	Source      string    `json:"source"`
}

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

// countDownload tells analytics. The address stays here: only its hash of the
// day is sent. Bots do not count, and a failure here does not stop the download.
func (a *api) countDownload(r *http.Request, project, version uuid.UUID) {
	if visitor.Bot(r.UserAgent()) {
		return
	}
	hash, err := a.visitors.Hash(r.Context(), a.clientIP(r))
	if err == nil {
		d := downloadData{project, version, hash, r.Header.Get("CF-IPCountry"), "web"}
		if !countryCode.MatchString(d.Country) {
			d.Country = ""
		}
		err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
			_, err := event.Enqueue(r.Context(), tx, downloadRecorded, d)
			return err
		})
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "count download", "error", err)
	}
}

const maxLookup = 100

// lookup identifies files by hash among published versions.
func (a *api) lookup(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		SHA512s []string `json:"sha512s"`
	}](w, r)
	if !ok {
		return nil
	}
	if len(in.SHA512s) == 0 || len(in.SHA512s) > maxLookup ||
		slices.ContainsFunc(in.SHA512s, func(s string) bool { return !sha512Pattern.MatchString(s) }) {
		return httpx.Invalid("invalid_hashes", "send 1 to 100 lowercase hex SHA-512 hashes")
	}
	type match struct {
		SHA512    string    `json:"sha512"`
		Filename  string    `json:"filename"`
		Size      int64     `json:"size_bytes"`
		ProjectID uuid.UUID `json:"project_id"`
		VersionID uuid.UUID `json:"version_id"`
		Number    string    `json:"version_number"`
		Side      string    `json:"side"`
	}
	// ponytail: 1000 matches in total; a file reused across that many versions is cut off.
	rows, _ := a.pool.Query(r.Context(), `SELECT f.sha512, f.filename, f.size_bytes, v.project_id, v.id, v.version_number, v.side
		FROM version_files f JOIN versions v ON v.id = f.version_id JOIN projects p ON p.id = v.project_id
		WHERE f.sha512 = ANY($1) AND f.verdict <> 'malicious' AND v.status = 'published'
			AND p.visibility IN ('public', 'unlisted') ORDER BY f.sha512, v.id LIMIT 1000`, in.SHA512s)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[match])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

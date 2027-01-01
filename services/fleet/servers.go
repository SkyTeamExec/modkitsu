package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const (
	installTime = 30 * time.Minute // downloads on a slow line
	powerTime   = time.Minute      // a server must not stop hours after it was asked to
)

type gameServer struct {
	ID      uuid.UUID `json:"id"`
	OwnerID uuid.UUID `json:"owner_id" db:"owner_id"`
	// Permissions are those of whoever asks.
	Permissions []string          `json:"permissions,omitempty" db:"-"`
	NodeID      uuid.UUID         `json:"node_id"`
	Name        string            `json:"name"`
	Loader      string            `json:"loader"`
	GameVersion string            `json:"game_version"`
	Build       string            `json:"build"`
	Runtime     string            `json:"runtime"`
	MemoryMB    int               `json:"memory_mb" db:"memory_mb"`
	CPUPercent  int               `json:"cpu_percent" db:"cpu_percent"`
	DiskMB      int               `json:"disk_mb" db:"disk_mb"` // 0: it shares what is left
	Port        int               `json:"port"`
	Properties  map[string]string `json:"properties"`
	AutoRestart bool              `json:"auto_restart"`
	Relay       bool              `json:"relay"` // players come through a relay and no port is open
	Status      string            `json:"status"`
	Error       string            `json:"error"`
	MemoryUsed  int               `json:"memory_used_mb" db:"memory_used_mb"`
	DiskUsed    int               `json:"disk_used_mb" db:"disk_used_mb"`
	Code        string            `json:"code"` // of its invitation
	Public      bool              `json:"public"`
	OnlineMode  bool              `json:"online_mode"`
	Players     int               `json:"players"`
	PlayersMost int               `json:"players_most"`
	Country     string            `json:"country"` // of its node
	// Snapshots is when the node makes some by itself; null: never.
	Snapshots *nodeproto.SnapshotRule `json:"snapshots"`
	CreatedAt time.Time               `json:"created_at"`
	Install   json.RawMessage         `json:"-"`
}

const serverColumns = `id, owner_id, node_id, name, loader, game_version, build, runtime, memory_mb, cpu_percent, disk_mb, port,
	properties, auto_restart, relay, status, error, memory_used_mb, disk_used_mb, snapshots, created_at, install,
	code, public, online_mode, players, players_most, (SELECT n.country FROM nodes n WHERE n.id = servers.node_id) AS country`

// shownStatus is the status in SQL as people see it: what ran when its node went
// away may run or not. connected is the parameter with the nodes that are there.
func shownStatus(connected string) string {
	return "CASE WHEN status IN ('starting', 'running', 'stopping') AND NOT node_id = ANY(" + connected + "::uuid[]) THEN 'offline' ELSE status END"
}

// shown is shownStatus for a server that was read.
func (a *api) shown(s gameServer) gameServer {
	if slices.Contains([]string{nodeproto.Starting, nodeproto.Running, nodeproto.Stopping}, s.Status) && a.hub.conn(s.NodeID) == nil {
		s.Status = "offline"
	}
	return s
}

var propertyKey = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,63}$`)

// managed are the settings ModKitsu decides: the port it recorded, and no RCON,
// which would be a way in that nobody watches.
var managed = []string{"server-port", "server-ip", "enable-rcon", "rcon.port", "rcon.password", "query.port"}

func checkProperties(p map[string]string) error {
	bad := httpx.Invalid("invalid_properties", "at most 100 server.properties, one line each; the port and RCON are set by ModKitsu")
	if len(p) > 100 {
		return bad
	}
	for k, v := range p {
		if !propertyKey.MatchString(k) || slices.Contains(managed, k) || !text(v, 0, 500) || strings.ContainsAny(v, "\r\n") {
			return bad
		}
	}
	return nil
}

func (s gameServer) spec(in install, java nodeproto.Download) nodeproto.Server {
	return nodeproto.Server{ID: s.ID, Runtime: s.Runtime, MemoryMB: s.MemoryMB, CPUPercent: s.CPUPercent, DiskMB: s.DiskMB, Port: s.Port,
		JavaMajor: in.JavaMajor, Java: java, Jar: in.Jar, Properties: s.Properties, EULA: true, AutoRestart: s.AutoRestart, Local: s.Relay,
		Setup: in.Setup, Software: strings.TrimSpace(s.Loader + " " + s.GameVersion), Snapshots: s.Snapshots}
}

// stored is what is kept of an install, to send the node the same again.
type stored struct {
	install
	Java nodeproto.Download `json:"java"`
}

func (s gameServer) apply(reinstall bool) (nodeproto.Apply, error) {
	var in stored
	if err := json.Unmarshal(s.Install, &in); err != nil {
		return nodeproto.Apply{}, err
	}
	return nodeproto.Apply{Server: s.spec(in.install, in.Java), Reinstall: reinstall}, nil
}

func (a *api) listLoaders(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": loaderList, "next_cursor": nil})
	return nil
}

func (a *api) listVersions(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	versions, err := a.catalogue.versions(r.Context(), r.PathValue("id"))
	if err != nil {
		return upstreamError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": versions, "next_cursor": nil})
	return nil
}

func modLoader(r *http.Request) (string, error) {
	switch loader := r.PathValue("id"); loader {
	case "fabric", "quilt", "neoforge", "forge":
		return loader, nil
	}
	return "", httpx.Invalid("unknown_loader", "only mod loaders have builds")
}

// loaderGames lists the released versions of the game that a mod loader is there for.
func (a *api) loaderGames(w http.ResponseWriter, r *http.Request) error {
	loader, err := modLoader(r)
	if err != nil {
		return err
	}
	versions, err := a.catalogue.versions(r.Context(), loader)
	if err != nil {
		return upstreamError(err)
	}
	items := []string{}
	for _, v := range versions {
		if v.Stable {
			items = append(items, v.ID)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

// loaderBuild tells a modpack which build of a mod loader goes with a version of the game.
func (a *api) loaderBuild(w http.ResponseWriter, r *http.Request) error {
	loader, err := modLoader(r)
	if err != nil {
		return err
	}
	game := r.URL.Query().Get("game_version")
	if game == "" || len(game) > 32 {
		return errUnknownVersion
	}
	found, err := a.catalogue.resolve(r.Context(), loader, game)
	if err != nil {
		return upstreamError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"build": found.Build})
	return nil
}

func upstreamError(err error) error {
	if _, ok := errors.AsType[*httpx.Error](err); ok {
		return err
	}
	return &httpx.Error{Status: http.StatusBadGateway, Code: "upstream_unavailable", Detail: "the download service did not answer; try again"}
}

type resources struct {
	Name        *string            `json:"name"`
	MemoryMB    *int               `json:"memory_mb"`
	CPUPercent  *int               `json:"cpu_percent"`
	DiskMB      *int               `json:"disk_mb"`
	Properties  *map[string]string `json:"properties"`
	AutoRestart *bool              `json:"auto_restart"`
	Relay       *bool              `json:"relay"`
	// Snapshots with every_hours 0 turns them off.
	Snapshots *nodeproto.SnapshotRule `json:"snapshots"`
}

// check holds a change to what the machine has.
func (in *resources) check(machine nodeproto.Hello) error {
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
		if !text(*in.Name, 1, 60) {
			return httpx.Invalid("invalid_name", "name must be 1 to 60 characters")
		}
	}
	if m := in.MemoryMB; m != nil {
		if *m < 512 || *m > machine.MemoryMB {
			return httpx.Invalid("invalid_memory", "memory must be at least 512 MB and at most what the node has")
		}
	}
	if c := in.CPUPercent; c != nil {
		if *c < 0 || *c > 100*max(machine.CPUs, 1) {
			return httpx.Invalid("invalid_cpu", "cpu_percent is 0 for no limit, up to 100 for each core of the node")
		}
	}
	if d := in.DiskMB; d != nil && *d != 0 && (*d < 1024 || *d > 1<<30) {
		return httpx.Invalid("invalid_disk", "disk_mb is 0 to share the disk, or at least 1024")
	}
	if err := checkSnapshots(in.Snapshots); err != nil {
		return err
	}
	if in.Properties != nil {
		return checkProperties(*in.Properties)
	}
	return nil
}

func (a *api) machine(ctx context.Context, id, owner uuid.UUID) (h nodeproto.Hello, maintenance bool, err error) {
	err = a.pool.QueryRow(ctx, "SELECT info, maintenance FROM nodes WHERE id = $1 AND owner_id = $2 AND revoked_at IS NULL",
		id, owner).Scan(&h, &maintenance)
	if errors.Is(err, pgx.ErrNoRows) {
		return h, false, httpx.ErrNotFound
	}
	return h, maintenance, err
}

func (a *api) createServer(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		NodeID      uuid.UUID `json:"node_id"`
		Loader      string    `json:"loader"`
		GameVersion string    `json:"game_version"`
		Runtime     string    `json:"runtime"`
		Port        int       `json:"port"`
		EULA        bool      `json:"eula"`
		resources
	}](w, r)
	if !ok {
		return nil
	}
	ctx, me := r.Context(), caller(r).UserID
	if !in.EULA {
		return httpx.Invalid("eula_required", "accept the Minecraft EULA to run a server: https://aka.ms/MinecraftEULA")
	}
	machine, _, err := a.machine(ctx, in.NodeID, me)
	if err != nil {
		return err
	}
	switch {
	case in.Name == nil || in.MemoryMB == nil:
		return httpx.Invalid("invalid_server", "name and memory_mb are required")
	case !slices.Contains(machine.Runtimes, in.Runtime):
		return httpx.Invalid("invalid_runtime", "the node does not have this runtime")
	case in.Port < 1024 || in.Port > 65535:
		return httpx.Invalid("invalid_port", "port must be 1024 to 65535")
	case !text(in.GameVersion, 1, 40):
		return errUnknownVersion
	}
	p, err := a.planFor(ctx, a.pool, me)
	if err != nil {
		return err
	}
	if err := in.check(machine); err != nil {
		return err
	}
	installed, build, err := a.software(ctx, in.Loader, in.GameVersion, machine.Arch)
	if err != nil {
		return err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	s := gameServer{ID: id, OwnerID: me, Permissions: ownerPermissions(), NodeID: in.NodeID, Name: *in.Name, Loader: in.Loader, GameVersion: in.GameVersion, Build: build, Install: installed,
		Runtime: in.Runtime, MemoryMB: *in.MemoryMB, Port: in.Port, Properties: map[string]string{}, AutoRestart: true, Status: "installing", OnlineMode: true}
	if in.CPUPercent != nil {
		s.CPUPercent = *in.CPUPercent
	}
	s.DiskMB = value(in.DiskMB)
	if in.Snapshots != nil && in.Snapshots.EveryHours > 0 {
		s.Snapshots = in.Snapshots
	}
	if in.Properties != nil && *in.Properties != nil {
		s.Properties = *in.Properties
	}
	if in.AutoRestart != nil {
		s.AutoRestart = *in.AutoRestart
	}
	if in.Relay != nil {
		s.Relay = *in.Relay
	}
	var cmd nodeproto.Command
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, me); err != nil {
			return err
		}
		var have int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM servers WHERE owner_id = $1", me).Scan(&have); err != nil {
			return err
		}
		if err := within(p.Limits.Servers, have, "servers"); err != nil {
			return err
		}
		if err := room(ctx, tx, gameServer{}, s); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO servers (id, node_id, owner_id, name, loader, game_version, build, runtime,
			memory_mb, cpu_percent, port, properties, auto_restart, relay, install, snapshots, eula_accepted_by, disk_mb)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $3, $17) RETURNING created_at, code`,
			s.ID, s.NodeID, me, s.Name, s.Loader, s.GameVersion, s.Build, s.Runtime, s.MemoryMB, s.CPUPercent, s.Port,
			s.Properties, s.AutoRestart, s.Relay, s.Install, s.Snapshots, s.DiskMB).Scan(&s.CreatedAt, &s.Code)
		if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.Code == "23505" {
			return httpx.Conflict("port_taken", "another server on this node uses this port")
		}
		if err != nil {
			return err
		}
		apply, err := s.apply(false)
		if err != nil {
			return err
		}
		if cmd, err = queue(ctx, tx, s.NodeID, &s.ID, me, nodeproto.ServerApply, apply, installTime); err != nil {
			return err
		}
		return audit(ctx, tx, me, "server.create", s.ID, map[string]any{"loader": s.Loader, "version": s.GameVersion, "eula": true})
	})
	if err != nil {
		return err
	}
	a.deliver(ctx, s.NodeID, cmd)
	if s.Relay {
		a.tellRelayed(ctx, s.NodeID)
	}
	httpx.WriteJSON(w, http.StatusCreated, s)
	return nil
}

// myServer reads the server of the path for someone who has need on it. Those
// without any role there are told it does not exist.
// serverAt is the server in the path, with what whoever asks may do to it.
func (a *api) serverAt(r *http.Request) (s gameServer, err error) {
	if err := a.open(r); err != nil {
		return s, err
	}
	id, err := pathID(r)
	if err != nil {
		return s, err
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+serverColumns+" FROM servers WHERE id = $1", id)
	s, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[gameServer])
	if errors.Is(err, pgx.ErrNoRows) {
		return s, httpx.ErrNotFound
	}
	if err != nil {
		return s, err
	}
	s.Permissions, err = a.permissions(r.Context(), s, caller(r).UserID)
	return s, err
}

func (a *api) myServer(r *http.Request, need string) (gameServer, error) {
	s, err := a.serverAt(r)
	switch {
	case err != nil:
		return s, err
	case len(s.Permissions) == 0:
		return s, httpx.ErrNotFound
	case need != "" && !slices.Contains(s.Permissions, need):
		return s, errForbidden
	}
	return s, nil
}

// joinable is the server in the path for somebody who may join it, as one of its people or because it is public.
func (a *api) joinable(r *http.Request) (gameServer, error) {
	s, err := a.serverAt(r)
	if err != nil {
		return s, err
	}
	may, err := a.mayJoin(r.Context(), s, caller(r).UserID)
	switch {
	case err != nil || may:
		return s, err
	case len(s.Permissions) == 0:
		return s, httpx.ErrNotFound
	}
	return s, errForbidden
}

func (a *api) listServers(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	limit, before, err := paging(r)
	if err != nil {
		return err
	}
	f, err := a.filters(r)
	if err != nil {
		return err
	}
	// Your own, and those you have a role on.
	rows, _ := a.pool.Query(r.Context(), "SELECT "+serverColumns+` FROM servers WHERE id < $2 AND (owner_id = $1 OR EXISTS (
		SELECT 1 FROM members m WHERE m.user_id = $1 AND m.accepted_at IS NOT NULL AND m.scope_id IN (servers.id, servers.node_id)))
		AND ($4 = '' OR strpos(lower(name), lower($4)) > 0) AND ($5 = '' OR `+shownStatus("$7")+` = ANY(string_to_array($5, ','))) AND ($6::uuid IS NULL OR node_id = $6)
		ORDER BY id DESC LIMIT $3`, caller(r).UserID, before, limit+1, f.q, f.status, f.node, f.connected)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[gameServer])
	if err != nil {
		return err
	}
	var next *uuid.UUID
	if len(items) > limit {
		items = items[:limit]
		next = &items[limit-1].ID
	}
	for i := range items {
		items[i] = a.shown(items[i])
		if items[i].Permissions, err = a.permissions(r.Context(), items[i], caller(r).UserID); err != nil {
			return err
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
	return nil
}

func (a *api) getServer(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, "")
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, a.shown(s))
	return nil
}

// change runs write and queues the command it returns, all or nothing.
func (a *api) change(r *http.Request, s gameServer, action string, ttl time.Duration, kind string, write func(ctx context.Context, tx pgx.Tx) (any, error)) error {
	ctx, me := r.Context(), caller(r).UserID
	var cmd nodeproto.Command
	people := a.viewers(ctx, s.ID) // now, as it may be removed
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, s.OwnerID); err != nil {
			return err
		}
		payload, err := write(ctx, tx)
		if err != nil {
			return err
		}
		if cmd, err = queue(ctx, tx, s.NodeID, &s.ID, me, kind, payload, ttl); err != nil {
			return err
		}
		return audit(ctx, tx, me, action, s.ID, nil)
	})
	if err != nil {
		return err
	}
	if kind != nodeproto.ServerConsole { // which no page shows, except in the console
		event.Changed(ctx, people...)
	}
	a.deliver(ctx, s.NodeID, cmd)
	return nil
}

func (a *api) patchServer(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permStartup)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[resources](w, r)
	if !ok {
		return nil
	}
	ctx := r.Context()
	machine, _, err := a.machine(ctx, s.NodeID, s.OwnerID)
	if err != nil {
		return err
	}
	if err := in.check(machine); err != nil {
		return err
	}
	var properties map[string]string
	if in.Properties != nil {
		properties = *in.Properties
	}
	err = a.change(r, s, "server.update", installTime, nodeproto.ServerApply, func(ctx context.Context, tx pgx.Tx) (any, error) {
		rows, _ := tx.Query(ctx, `UPDATE servers SET name = coalesce($2, name), memory_mb = coalesce($3, memory_mb),
			cpu_percent = coalesce($4, cpu_percent), properties = coalesce($5, properties), auto_restart = coalesce($6, auto_restart),
			relay = coalesce($7, relay), snapshots = CASE WHEN $8 THEN NULL ELSE coalesce($9, snapshots) END, disk_mb = coalesce($10, disk_mb)
			WHERE id = $1 RETURNING `+serverColumns, s.ID, in.Name, in.MemoryMB, in.CPUPercent, properties, in.AutoRestart, in.Relay,
			in.Snapshots != nil && in.Snapshots.EveryHours == 0, in.Snapshots, in.DiskMB)
		may, was := s.Permissions, s
		if s, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[gameServer]); err != nil {
			return nil, err
		}
		s.Permissions = may
		if s.DiskMB > 0 && s.DiskMB != was.DiskMB && s.DiskMB < s.DiskUsed {
			return nil, httpx.Conflict("disk_in_use", "the server has more files than that; delete some first")
		}
		if err := room(ctx, tx, was, s); err != nil {
			return nil, err
		}
		return s.apply(false)
	})
	if err != nil {
		return err
	}
	if in.Relay != nil {
		a.tellRelayed(ctx, s.NodeID)
		if !*in.Relay {
			a.hub.kick(func(p slot) bool { return p.Server == s.ID })
		}
	}
	httpx.WriteJSON(w, http.StatusOK, a.shown(s))
	return nil
}

func (a *api) reinstallServer(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permStartup)
	if err != nil {
		return err
	}
	if err := secured(r); err != nil {
		return err
	}
	if r.ContentLength != 0 { // with a version of the game: the newest build for it
		in, ok := httpx.DecodeJSON[struct {
			GameVersion string `json:"game_version"`
		}](w, r)
		if !ok {
			return nil
		}
		if s, err = a.moveTo(r.Context(), s, in.GameVersion); err != nil {
			return err
		}
	}
	err = a.change(r, s, "server.reinstall", installTime, nodeproto.ServerApply, func(ctx context.Context, tx pgx.Tx) (any, error) {
		if _, err := tx.Exec(ctx, "UPDATE servers SET status = 'installing', error = '', game_version = $2, build = $3, install = $4 WHERE id = $1",
			s.ID, s.GameVersion, s.Build, s.Install); err != nil {
			return nil, err
		}
		return s.apply(true)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

// moveTo is s with the newest build of its software for version. Nothing is stored yet.
func (a *api) moveTo(ctx context.Context, s gameServer, version string) (gameServer, error) {
	if !text(version, 1, 40) {
		return s, errUnknownVersion
	}
	// The files of the old version would be changed below a game that uses them.
	if version != s.GameVersion && slices.Contains([]string{"starting", "running", "stopping"}, s.Status) {
		return s, httpx.Conflict("running", "stop the server before you change its version")
	}
	machine, _, err := a.machine(ctx, s.NodeID, s.OwnerID)
	if err != nil {
		return s, err
	}
	if s.Install, s.Build, err = a.software(ctx, s.Loader, version, machine.Arch); err != nil {
		return s, err
	}
	s.GameVersion = version
	return s, nil
}

// software finds what to install for a version: what is stored of it, and its build.
func (a *api) software(ctx context.Context, loader, version, arch string) (json.RawMessage, string, error) {
	found, err := a.catalogue.resolve(ctx, loader, version)
	if err != nil {
		return nil, "", upstreamError(err)
	}
	java, err := a.catalogue.jre(ctx, found.JavaMajor, arch)
	if err != nil {
		return nil, "", upstreamError(err)
	}
	b, err := json.Marshal(stored{found, java})
	return b, found.Build, err
}

func (a *api) powerServer(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permPower)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		Action string `json:"action"`
	}](w, r)
	if !ok {
		return nil
	}
	if !slices.Contains([]string{"start", "stop", "restart", "kill"}, in.Action) {
		return httpx.Invalid("invalid_action", "action is start, stop, restart or kill")
	}
	_, maintenance, err := a.machine(r.Context(), s.NodeID, s.OwnerID)
	if err != nil {
		return err
	}
	starts := in.Action == "start" || in.Action == "restart"
	switch {
	case starts && maintenance:
		return httpx.Conflict("maintenance", "the node is in maintenance")
	case starts && (s.Status == "installing" || s.Status == "failed"):
		return httpx.Conflict("not_installed", "the server is not installed")
	case a.hub.conn(s.NodeID) == nil:
		return errOffline
	}
	err = a.change(r, s, "server."+in.Action, powerTime, nodeproto.ServerPower, func(ctx context.Context, tx pgx.Tx) (any, error) {
		// A smaller plan deletes nothing, but what exceeds it does not start.
		if starts {
			p, err := a.planFor(ctx, tx, s.OwnerID)
			if err != nil {
				return nil, err
			}
			var before int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM servers WHERE owner_id = $1 AND id < $2", s.OwnerID, s.ID).Scan(&before); err != nil {
				return nil, err
			}
			if err := within(p.Limits.Servers, before, "running servers"); err != nil {
				return nil, err
			}
		}
		return nodeproto.Power{ID: s.ID, Action: in.Action}, nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

func (a *api) deleteServer(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permDelete)
	if err != nil {
		return err
	}
	if err := secured(r); err != nil {
		return err
	}
	// Queued even for a node that is away: it removes the files when it returns.
	err = a.change(r, s, "server.delete", 30*24*time.Hour, nodeproto.ServerDelete, func(ctx context.Context, tx pgx.Tx) (any, error) {
		_, err := tx.Exec(ctx, "DELETE FROM servers WHERE id = $1", s.ID)
		return nodeproto.Power{ID: s.ID}, err
	})
	if err != nil {
		return err
	}
	if s.Relay {
		a.tellRelayed(r.Context(), s.NodeID)
		a.hub.kick(func(p slot) bool { return p.Server == s.ID })
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// installed records how an install ended.
func (a *api) installed(ctx context.Context, r nodeproto.Result) error {
	var server uuid.UUID
	defer func() {
		if server != uuid.Nil {
			event.Changed(ctx, a.viewers(ctx, server)...)
		}
	}()
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var actor *uuid.UUID
		var before string
		err := tx.QueryRow(ctx, `UPDATE servers s SET error = $2, status = CASE
				WHEN $2 <> '' THEN 'failed' WHEN s.status IN ('installing', 'failed') THEN 'stopped' ELSE s.status END
			FROM commands c WHERE c.id = $1 AND c.server_id = s.id AND c.kind = $3
			RETURNING s.id, c.actor_id, old.status`, r.ID, clip(r.Error, 500), nodeproto.ServerApply).Scan(&server, &actor, &before)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || actor == nil || before != "installing" {
			return err // a change of settings is not an install
		}
		what := alertInstalled
		if r.Error != "" {
			what = alertNotDone
		}
		_, err = event.Enqueue(ctx, tx, alertRaised, alert{Alert: what, ServerID: &server, UserIDs: []uuid.UUID{*actor}})
		return err
	})
}

// states takes what a node says its servers are doing. It speaks only for its own.
// playerName is what the game allows; a server may claim anything.
var playerName = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)

func (a *api) states(ctx context.Context, node uuid.UUID, servers []nodeproto.ServerState, samples map[uuid.UUID]*sample) error {
	for _, s := range servers {
		if !slices.Contains([]string{nodeproto.Stopped, nodeproto.Starting, nodeproto.Running, nodeproto.Stopping, nodeproto.Crashed}, s.Status) {
			continue
		}
		// The words are ours; the node only picks which.
		why := ""
		if s.Status == nodeproto.Crashed {
			why = "It stopped with an error. The console shows what happened."
			if s.Reason == nodeproto.CrashMemory {
				why = "It ran out of memory. Give it more memory, or use fewer mods or plugins."
			}
		}
		if s.Reason == nodeproto.DiskFull {
			why = "It filled the storage it was given, so it was stopped. Delete files, or give it more storage."
		}
		in := nodeproto.Players{}
		if s.Players != nil && s.Status == nodeproto.Running {
			in = nodeproto.Players{Online: max(s.Players.Online, 0), Most: max(s.Players.Most, 0)}
			for _, name := range s.Players.Names {
				if playerName.MatchString(name) && len(in.Names) < nodeproto.MostNames {
					in.Names = append(in.Names, name)
				}
			}
		}
		in.Names = append([]string{}, in.Names...)
		var told, news, moved, public bool
		err := a.pool.QueryRow(ctx, `UPDATE servers SET status = $3, memory_used_mb = $4, error = $5, disk_used_mb = $6,
			online_mode = $7, players = $8, players_most = $9, player_names = $10, since = $11,
			crash_told_at = CASE WHEN $3 = 'running' AND crash_told_at < now() - interval '10 minutes' THEN NULL ELSE crash_told_at END
			WHERE id = $1 AND node_id = $2 AND status NOT IN ('installing', 'failed') RETURNING crash_told_at IS NOT NULL, old.status <> new.status,
				(old.players, old.player_names) IS DISTINCT FROM (new.players, new.player_names), public AND NOT hidden`,
			s.ID, node, s.Status, max(s.MemoryMB, 0), why, max(s.DiskMB, 0), s.OnlineMode, in.Online, in.Most, in.Names, s.Since).Scan(&told, &news, &moved, &public)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if news {
			event.Changed(ctx, a.viewers(ctx, s.ID)...)
		}
		if news || moved {
			// Who comes and goes is said outright: thousands may look at the list.
			var data any
			if !news {
				data = map[string]any{"id": s.ID, "players": in.Online, "players_most": in.Most, "player_names": in.Names}
			}
			event.Tell(ctx, "server."+s.ID.String(), data)
			if public {
				event.Tell(ctx, event.LiveServers, data)
			}
		}
		now := sample{At: time.Now(), CPU: s.CPUPercent, MemoryMB: max(s.MemoryMB, 0), DiskMB: max(s.DiskMB, 0)}
		if s.Traffic != nil {
			now.ReceivedTotal, now.SentTotal = new(max(s.Traffic.Received, 0)), new(max(s.Traffic.Sent, 0))
		}
		samples[s.ID] = a.metrics.add(s.ID, now)
		if s.Status == nodeproto.Crashed && !told {
			if err := a.crashed(ctx, s.ID, s.Reason); err != nil {
				return err
			}
		}
	}
	return nil
}

// figures is the usage of the node itself, without the servers in it.
func figures(u *nodeproto.Usage) *nodeproto.Usage {
	if u == nil {
		return nil
	}
	f := *u
	f.Servers = nil
	return &f
}

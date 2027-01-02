package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/UnknowUser0/modkitsu/agent/update"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const tokenLife = 10 * time.Minute

var errMFA = &httpx.Error{Status: http.StatusForbidden, Code: "mfa_required",
	Detail: "Two-factor authentication is required. Anyone who gets into your account can control your servers and your VPS, so turn it on to protect them."}

// secured refuses what only a session with a second factor may do.
func secured(r *http.Request) error {
	if !caller(r).MFA {
		return errMFA
	}
	return nil
}

type node struct {
	ID          uuid.UUID       `json:"id"`
	Name        string          `json:"name"`
	Location    string          `json:"location"`
	Country     string          `json:"country"` // where it connects from; empty: not known
	Description string          `json:"description"`
	Maintenance bool            `json:"maintenance"`
	LastSeenAt  *time.Time      `json:"last_seen_at"`
	CreatedAt   time.Time       `json:"created_at"`
	Info        json.RawMessage `json:"info"`
	Usage       json.RawMessage `json:"usage"`
	Online      bool            `json:"online" db:"-"`
	Servers     int             `json:"servers"`
	Allocated   allocation      `json:"allocated" db:"-"`
	Update      *agentUpdate    `json:"update" db:"-"`
	AutoUpdate  bool            `json:"auto_update"` // whether ModKitsu asks it to by itself
}

// agentUpdate is there while the agent of a node is older than the one of this ModKitsu.
type agentUpdate struct {
	Version string `json:"version"`
	Command string `json:"command"` // to run on the machine; empty if the agent can do it itself
	Button  bool   `json:"button"`  // it can be told to; older agents update themselves unasked
}

func (a *api) updateOf(info json.RawMessage) *agentUpdate {
	var h nodeproto.Hello
	if json.Unmarshal(info, &h) != nil || !update.Newer(update.Version, h.Version) {
		return nil
	}
	u := &agentUpdate{Version: update.Version}
	if !h.Updates || !a.offered() {
		u.Command = "curl -fsSL " + a.publicURL + "/agent.sh | sudo sh -s -- --url " + a.publicURL
	} else {
		u.Button = update.Newer(h.Version, "3") // the first that waits to be told
	}
	return u
}

const nodeColumns = `id, name, location, country, description, maintenance, last_seen_at, created_at, info, usage,
	(SELECT count(*) FROM servers s WHERE s.node_id = nodes.id) AS servers, agent_auto_update AS auto_update`

// sane bounds what a node says about itself before it is stored and shown.
func sane(h nodeproto.Hello) bool {
	return text(h.Version, 0, 40) && text(h.OS, 0, 40) && text(h.Arch, 0, 20) && h.CPUs >= 0 && h.CPUs <= 4096 &&
		h.MemoryMB >= 0 && h.MemoryMB <= 1<<30 && len(h.Runtimes) <= 3 &&
		!slices.ContainsFunc(h.Runtimes, func(r string) bool { return r != "native" && r != "podman" && r != "docker" })
}

func (a *api) countNodes(ctx context.Context, tx pgx.Tx, owner uuid.UUID) error {
	p, err := a.planFor(ctx, tx, owner)
	if err != nil {
		return err
	}
	var have int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM nodes WHERE owner_id = $1 AND revoked_at IS NULL", owner).Scan(&have); err != nil {
		return err
	}
	return within(p.Limits.Nodes, have, "nodes")
}

func (a *api) createEnrollment(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	if err := secured(r); err != nil {
		return err
	}
	ctx, owner := r.Context(), caller(r).UserID
	token := rand.Text()
	hash := sha256.Sum256([]byte(token))
	expires := time.Now().Add(tokenLife)
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, owner); err != nil {
			return err
		}
		if err := a.countNodes(ctx, tx, owner); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM enrollments WHERE owner_id = $1 AND (expires_at < now() OR used_at IS NOT NULL)", owner); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO enrollments (token_hash, owner_id, expires_at) VALUES ($1, $2, $3)", hash[:], owner, expires); err != nil {
			return err
		}
		return audit(ctx, tx, owner, "node.enrollment", uuid.Nil, nil)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"token": token, "expires_at": expires,
		"command": "curl -fsSL " + a.publicURL + "/agent.sh | sudo sh -s -- --url " + a.publicURL + " --token " + token})
	return nil
}

// enroll is called by the agent with the token its owner was given.
func (a *api) enroll(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Token   string          `json:"token"`
		SignKey []byte          `json:"sign_key"`
		BoxKey  []byte          `json:"box_key"`
		Hello   nodeproto.Hello `json:"hello"`
	}](w, r)
	if !ok {
		return nil
	}
	if len(in.SignKey) != 32 || len(in.BoxKey) != 32 || !sane(in.Hello) {
		return httpx.Invalid("invalid_node", "the agent sent something this version does not understand")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	hash := sha256.Sum256([]byte(in.Token))
	bad := &httpx.Error{Status: http.StatusUnauthorized, Code: "invalid_token", Detail: "this token is used, expired or unknown; make a new one"}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var owner uuid.UUID
		err := tx.QueryRow(ctx, `UPDATE enrollments SET used_at = now()
			WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now() RETURNING owner_id`, hash[:]).Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return bad
		}
		if err != nil {
			return err
		}
		if err := lockOwner(ctx, tx, owner); err != nil {
			return err
		}
		if err := a.countNodes(ctx, tx, owner); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO nodes (id, owner_id, name, sign_key, box_key, info)
			VALUES ($1, $2, $6, $3, $4, $5)`, id, owner, in.SignKey, in.BoxKey, in.Hello, "Node "+id.String()[32:])
		if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.Code == "23505" {
			return httpx.Conflict("node_exists", "this key is already enrolled")
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, owner, "node.enroll", id, nil)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"node_id": id})
	return nil
}

// myNode reads the node of the path. Anybody else's is not there.
// Members of a node are given access here once roles exist.
func (a *api) myNode(r *http.Request) (n node, err error) {
	if err := a.open(r); err != nil {
		return n, err
	}
	id, err := pathID(r)
	if err != nil {
		return n, err
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+nodeColumns+" FROM nodes WHERE id = $1 AND owner_id = $2 AND revoked_at IS NULL",
		id, caller(r).UserID)
	n, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[node])
	if errors.Is(err, pgx.ErrNoRows) {
		return n, httpx.ErrNotFound
	}
	if err != nil {
		return n, err
	}
	n.Online, n.Update = a.hub.conn(n.ID) != nil, a.updateOf(n.Info)
	return n, a.given(r.Context(), &n)
}

func (a *api) listNodes(w http.ResponseWriter, r *http.Request) error {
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
	rows, _ := a.pool.Query(r.Context(), "SELECT "+nodeColumns+` FROM nodes WHERE owner_id = $1 AND revoked_at IS NULL AND id < $2
		AND ($4 = '' OR strpos(lower(name || ' ' || location), lower($4)) > 0) AND ($5::boolean IS NULL OR (id = ANY($6::uuid[])) = $5)
		ORDER BY id DESC LIMIT $3`, caller(r).UserID, before, limit+1, f.q, f.online, f.connected)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[node])
	if err != nil {
		return err
	}
	var next *uuid.UUID
	if len(items) > limit {
		items = items[:limit]
		next = &items[limit-1].ID
	}
	for i := range items {
		items[i].Online, items[i].Update = a.hub.conn(items[i].ID) != nil, a.updateOf(items[i].Info)
		if err := a.given(r.Context(), &items[i]); err != nil {
			return err
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
	return nil
}

func (a *api) getNode(w http.ResponseWriter, r *http.Request) error {
	n, err := a.myNode(r)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, n)
	return nil
}

func (a *api) patchNode(w http.ResponseWriter, r *http.Request) error {
	n, err := a.myNode(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		Name        *string `json:"name"`
		Location    *string `json:"location"`
		Description *string `json:"description"`
		Maintenance *bool   `json:"maintenance"`
		AutoUpdate  *bool   `json:"auto_update"`
	}](w, r)
	if !ok {
		return nil
	}
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
		if !text(*in.Name, 1, 60) {
			return httpx.Invalid("invalid_name", "name must be 1 to 60 characters")
		}
	}
	if in.Location != nil && !text(*in.Location, 0, 60) || in.Description != nil && !text(*in.Description, 0, 500) {
		return httpx.Invalid("invalid_node", "location is at most 60 characters, description at most 500")
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `UPDATE nodes SET name = coalesce($2, name), location = coalesce($3, location),
			description = coalesce($4, description), maintenance = coalesce($5, maintenance), agent_auto_update = coalesce($6, agent_auto_update)
			WHERE id = $1 AND revoked_at IS NULL RETURNING `+nodeColumns, n.ID, in.Name, in.Location, in.Description, in.Maintenance, in.AutoUpdate)
		online, given, newer := n.Online, n.Allocated, n.Update
		if n, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[node]); err != nil {
			return err
		}
		n.Online, n.Allocated, n.Update = online, given, newer
		return audit(ctx, tx, caller(r).UserID, "node.update", n.ID, nil)
	})
	if err != nil {
		return err
	}
	if in.AutoUpdate != nil && *in.AutoUpdate {
		a.autoUpdate(ctx, n.ID)
	}
	httpx.WriteJSON(w, http.StatusOK, n)
	return nil
}

// autoUpdate asks the agent of a node to update, if its owner wants that and there is
// something for it to take. The agent checks the signature itself.
func (a *api) autoUpdate(ctx context.Context, node uuid.UUID) {
	ctx = context.WithoutCancel(ctx)
	if a.hub.conn(node) == nil {
		return // it is asked when it connects
	}
	var info json.RawMessage
	var wanted bool
	err := a.pool.QueryRow(ctx, "SELECT info, agent_auto_update FROM nodes WHERE id = $1", node).Scan(&info, &wanted)
	if u := a.updateOf(info); err == nil && wanted && u != nil && u.Button {
		var cmd nodeproto.Command
		if err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) (err error) {
			cmd, err = queue(ctx, tx, node, nil, uuid.Nil, nodeproto.AgentUpdate, nil, 10*time.Minute)
			return err
		}); err == nil {
			a.deliver(ctx, node, cmd)
		}
	}
	if err != nil {
		slog.WarnContext(ctx, "agent not asked to update", "node", node, "error", err)
	}
}

// updateNode is the owner pressing the button.
func (a *api) updateNode(w http.ResponseWriter, r *http.Request) error {
	n, err := a.myNode(r)
	if err != nil {
		return err
	}
	switch {
	case n.Update == nil:
		return httpx.Conflict("up_to_date", "the agent of this node is up to date")
	case !n.Update.Button:
		return httpx.Conflict("by_hand", "this agent cannot be told to update from here")
	}
	res, err := a.ask(r.Context(), n.ID, caller(r).UserID, nodeproto.AgentUpdate, nil, 45*time.Second)
	if err != nil {
		return err
	}
	if res.Error != "" {
		return httpx.Conflict("node_error", clip(res.Error, 500))
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

// deleteNode cuts the node off. What runs on the machine keeps running: it is the
// owner's, and ModKitsu only stops being able to reach it.
func (a *api) deleteNode(w http.ResponseWriter, r *http.Request) error {
	n, err := a.myNode(r)
	if err != nil {
		return err
	}
	if err := secured(r); err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE nodes SET revoked_at = now(), usage = NULL WHERE id = $1", n.ID); err != nil {
			return err
		}
		// The machine keeps its files; ModKitsu forgets the servers and their place in the plan.
		if _, err := tx.Exec(ctx, "DELETE FROM servers WHERE node_id = $1", n.ID); err != nil {
			return err
		}
		return audit(ctx, tx, caller(r).UserID, "node.delete", n.ID, nil)
	})
	if err != nil {
		return err
	}
	a.hub.revoke(n.ID)
	a.hub.dropNode(n.ID)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) diagnoseNode(w http.ResponseWriter, r *http.Request) error {
	n, err := a.myNode(r)
	if err != nil {
		return err
	}
	res, err := a.ask(r.Context(), n.ID, caller(r).UserID, nodeproto.Diagnose, nil, 15*time.Second)
	if err != nil {
		return err
	}
	if res.Error != "" {
		return httpx.Conflict("node_error", clip(res.Error, 500))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"result": res.Data})
	return nil
}

package main

// Roles: the matrix of who may do what, and who was given which.

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	permJoin           = "join" // through the relay
	permConsoleRead    = "console.read"
	permConsoleCommand = "console.command"
	permPower          = "power"
	permFileRead       = "file.read"
	permFileWrite      = "file.write"
	permStartup        = "startup"
	permStartupCustom  = "startup.custom"
	permMembers        = "members"
	permDelete         = "server.delete"

	permSnapshot         = "backup.create" // and to see which there are
	permSnapshotRestore  = "backup.restore"
	permSnapshotDelete   = "backup.delete"
	permSnapshotDownload = "backup.download"
)

const (
	rolePlayer   = "player"
	roleViewer   = "viewer"
	roleOperator = "operator"
	roleAdmin    = "admin"
)

// Each role has what the one below it has, and more.
var roles = []string{rolePlayer, roleViewer, roleOperator, roleAdmin}

var rolePermissions = map[string][]string{
	rolePlayer: {permJoin},
	roleViewer: {permJoin, permConsoleRead},
	// file.read opens files that hold plugin credentials, so viewers have not got it.
	roleOperator: {permJoin, permConsoleRead, permConsoleCommand, permPower, permFileRead, permSnapshot},
	roleAdmin: {permJoin, permConsoleRead, permConsoleCommand, permPower, permFileRead, permFileWrite, permStartup, permMembers,
		permSnapshot, permSnapshotRestore, permSnapshotDelete, permSnapshotDownload},
}

func ownerPermissions() []string {
	return append(slices.Clone(rolePermissions[roleAdmin]), permStartupCustom, permDelete)
}

var errForbidden = &httpx.Error{Status: http.StatusForbidden, Code: "forbidden", Detail: "your role on this server does not allow this"}

type member struct {
	UserID   uuid.UUID  `json:"user_id"`
	Role     string     `json:"role"`
	Granted  []string   `json:"granted"`
	Revoked  []string   `json:"revoked"`
	Accepted *time.Time `json:"accepted_at" db:"accepted_at"`
}

// permissions of user on s: everything for the owner, else what the roles on the
// server and on its node add up to.
func (a *api) permissions(ctx context.Context, s gameServer, user uuid.UUID) ([]string, error) {
	if s.OwnerID == user {
		return ownerPermissions(), nil
	}
	rows, _ := a.pool.Query(ctx, `SELECT user_id, role, granted, revoked, accepted_at FROM members
		WHERE user_id = $1 AND accepted_at IS NOT NULL AND scope_id IN ($2, $3)`, user, s.ID, s.NodeID)
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[member])
	if err != nil {
		return nil, err
	}
	var have, taken []string
	for _, m := range found {
		have = append(append(have, rolePermissions[m.Role]...), m.Granted...)
		taken = append(taken, m.Revoked...)
	}
	slices.Sort(have)
	return slices.DeleteFunc(slices.Compact(have), func(p string) bool { return slices.Contains(taken, p) }), nil
}

// scoped is the server or node whose members are managed, and what the caller
// may give there.
type scoped struct {
	id, owner uuid.UUID
	rank      int      // roles below this one can be managed
	may       []string // permissions that can be granted
}

func (a *api) scope(r *http.Request, kind string) (s scoped, err error) {
	if kind == "server" {
		server, err := a.myServer(r, permMembers)
		if err != nil {
			return s, err
		}
		s = scoped{id: server.ID, owner: server.OwnerID, may: server.Permissions}
		s.rank = slices.Index(roles, roleAdmin)
		if server.OwnerID == caller(r).UserID {
			s.rank = len(roles)
		}
		return s, nil
	}
	n, err := a.myNode(r) // a node's members are its owner's alone
	if err != nil {
		return s, err
	}
	return scoped{id: n.ID, owner: caller(r).UserID, rank: len(roles), may: ownerPermissions()}, nil
}

func (a *api) listMembers(kind string) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		s, err := a.scope(r, kind)
		if err != nil {
			return err
		}
		rows, _ := a.pool.Query(r.Context(), "SELECT user_id, role, granted, revoked, accepted_at FROM members WHERE scope_id = $1 ORDER BY created_at, user_id", s.id)
		items, err := pgx.CollectRows(rows, pgx.RowToStructByName[member])
		if err != nil {
			return err
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "owner_id": s.owner, "next_cursor": nil})
		return nil
	}
}

type change struct {
	UserID  uuid.UUID `json:"user_id"`
	Role    string    `json:"role"`
	Granted []string  `json:"granted"`
	Revoked []string  `json:"revoked"`
}

// check holds a change to what the caller may hand out. Custom startup is the
// owner's alone to give, as is any role at or above the caller's own.
func (c *change) check(s scoped, me uuid.UUID) error {
	bad := httpx.Invalid("invalid_member", "give someone other than the owner a role: admin, operator, viewer or player")
	rank := slices.Index(roles, c.Role)
	if rank < 0 || c.UserID == uuid.Nil || c.UserID == s.owner {
		return bad
	}
	if c.UserID == me || rank >= s.rank {
		return errForbidden
	}
	if c.Granted == nil {
		c.Granted = []string{}
	}
	if c.Revoked == nil {
		c.Revoked = []string{}
	}
	all := ownerPermissions()
	for _, p := range append(slices.Clone(c.Granted), c.Revoked...) {
		if !slices.Contains(all, p) || p == permDelete {
			return bad
		}
	}
	for _, p := range c.Granted {
		if !slices.Contains(s.may, p) || p == permStartupCustom && s.rank < len(roles) {
			return errForbidden
		}
	}
	return nil
}

// manageable refuses to touch someone whose role the caller could not have given.
func manageable(ctx context.Context, tx pgx.Tx, s scoped, user uuid.UUID) error {
	var role string
	err := tx.QueryRow(ctx, "SELECT role FROM members WHERE scope_id = $1 AND user_id = $2", s.id, user).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err == nil && slices.Index(roles, role) >= s.rank {
		return errForbidden
	}
	return err
}

func (a *api) addMember(kind string) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		s, err := a.scope(r, kind)
		if err != nil {
			return err
		}
		if err := secured(r); err != nil {
			return err
		}
		in, ok := httpx.DecodeJSON[change](w, r)
		if !ok {
			return nil
		}
		me := caller(r).UserID
		if err := in.check(s, me); err != nil {
			return err
		}
		err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
			if err := lockOwner(r.Context(), tx, s.owner); err != nil {
				return err
			}
			var have int
			if err := tx.QueryRow(r.Context(), "SELECT count(*) FROM members WHERE scope_id = $1", s.id).Scan(&have); err != nil {
				return err
			}
			if err := atMost(mostMembers, have, "members"); err != nil {
				return err
			}
			tag, err := tx.Exec(r.Context(), `INSERT INTO members (scope, scope_id, user_id, role, granted, revoked, invited_by)
				VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING`, kind, s.id, in.UserID, in.Role, in.Granted, in.Revoked, me)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return httpx.Conflict("already_member", "they are invited or a member already")
			}
			return audit(r.Context(), tx, me, "member.invite", s.id, in)
		})
		if err != nil {
			return err
		}
		event.Changed(r.Context(), append(a.viewers(r.Context(), s.id), in.UserID)...)
		w.WriteHeader(http.StatusCreated)
		return nil
	}
}

func (a *api) changeMember(kind string) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		s, err := a.scope(r, kind)
		if err != nil {
			return err
		}
		if err := secured(r); err != nil {
			return err
		}
		in, ok := httpx.DecodeJSON[change](w, r)
		if !ok {
			return nil
		}
		me := caller(r).UserID
		if in.UserID, err = uuid.Parse(r.PathValue("user_id")); err != nil {
			return httpx.ErrNotFound
		}
		if err := in.check(s, me); err != nil {
			return err
		}
		err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
			if err := manageable(r.Context(), tx, s, in.UserID); err != nil {
				return err
			}
			if _, err := tx.Exec(r.Context(), "UPDATE members SET role = $3, granted = $4, revoked = $5 WHERE scope_id = $1 AND user_id = $2",
				s.id, in.UserID, in.Role, in.Granted, in.Revoked); err != nil {
				return err
			}
			return audit(r.Context(), tx, me, "member.change", s.id, in)
		})
		if err != nil {
			return err
		}
		a.hub.shut(in.UserID) // an open console asks again, under the new role
		if slices.Contains(in.Revoked, permJoin) {
			a.hub.kick(func(p slot) bool { return p.User == in.UserID && (p.Server == s.id || p.node == s.id) })
		}
		event.Changed(r.Context(), append(a.viewers(r.Context(), s.id), in.UserID)...)
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

func (a *api) removeMember(kind string) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		if err := a.open(r); err != nil {
			return err
		}
		user, err := uuid.Parse(r.PathValue("user_id"))
		if err != nil {
			return httpx.ErrNotFound
		}
		me := caller(r).UserID
		var s scoped
		if user == me { // leaving needs nobody's permission
			if s.id, err = pathID(r); err != nil {
				return err
			}
		} else {
			if s, err = a.scope(r, kind); err != nil {
				return err
			}
			if err := secured(r); err != nil {
				return err
			}
		}
		err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
			if user != me {
				if err := manageable(r.Context(), tx, s, user); err != nil {
					return err
				}
			}
			tag, err := tx.Exec(r.Context(), "DELETE FROM members WHERE scope = $1 AND scope_id = $2 AND user_id = $3", kind, s.id, user)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return httpx.ErrNotFound
			}
			return audit(r.Context(), tx, me, "member.remove", s.id, map[string]any{"user_id": user})
		})
		if err != nil {
			return err
		}
		a.hub.shut(user)
		a.hub.kick(func(p slot) bool { return p.User == user && (p.Server == s.id || p.node == s.id) })
		event.Changed(r.Context(), append(a.viewers(r.Context(), s.id), user)...)
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

type invitation struct {
	Scope     string     `json:"scope"`
	ScopeID   uuid.UUID  `json:"id" db:"scope_id"`
	Name      string     `json:"name"`
	Role      string     `json:"role"`
	InvitedBy *uuid.UUID `json:"invited_by" db:"invited_by"`
	CreatedAt time.Time  `json:"created_at"`
}

func (a *api) listInvitations(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	rows, _ := a.pool.Query(r.Context(), `SELECT m.scope, m.scope_id, coalesce(s.name, n.name, '') AS name, m.role, m.invited_by, m.created_at
		FROM members m LEFT JOIN servers s ON s.id = m.scope_id LEFT JOIN nodes n ON n.id = m.scope_id
		WHERE m.user_id = $1 AND m.accepted_at IS NULL ORDER BY m.created_at DESC LIMIT 100`, caller(r).UserID)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[invitation])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

// invitationRow runs one statement on the caller's invitation.
func (a *api) invitationRow(w http.ResponseWriter, r *http.Request, action, sql string) error {
	if err := a.open(r); err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	me := caller(r).UserID
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), sql, id, me)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return audit(r.Context(), tx, me, action, id, nil)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) acceptInvitation(w http.ResponseWriter, r *http.Request) error {
	return a.invitationRow(w, r, "member.accept", "UPDATE members SET accepted_at = now() WHERE scope_id = $1 AND user_id = $2 AND accepted_at IS NULL")
}

func (a *api) declineInvitation(w http.ResponseWriter, r *http.Request) error {
	return a.invitationRow(w, r, "member.decline", "DELETE FROM members WHERE scope_id = $1 AND user_id = $2 AND accepted_at IS NULL")
}

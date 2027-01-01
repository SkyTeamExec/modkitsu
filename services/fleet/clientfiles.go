package main

// The scripts and settings players get from a server, such as those of KubeJS. The node puts them
// together and keeps back what holds a secret; nothing is given before the owner switches it on.

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const clientZip = ".client-files.zip"

var errOldNode = httpx.Conflict("node_too_old", "this node cannot put the files together yet; update its agent")

type clientFiles struct {
	On bool `json:"on"`
	nodeproto.Shared
}

type packed struct {
	mu   sync.Mutex
	at   time.Time
	what nodeproto.Shared
}

// packFiles has the node make the zip, at most once in a while however many join.
func (a *api) packFiles(ctx context.Context, s gameServer, actor uuid.UUID, fresh bool) (nodeproto.Shared, error) {
	v, _ := a.packs.LoadOrStore(s.ID, &packed{})
	have := v.(*packed)
	have.mu.Lock()
	defer have.mu.Unlock()
	if !fresh && time.Since(have.at) < modsKept {
		return have.what, nil
	}
	ctx = context.WithoutCancel(ctx) // the others wait for the same answer
	raw, err := a.fileOp(ctx, s, actor, nodeproto.FileOp{Op: "share", To: clientZip}, 2*time.Minute)
	if err != nil {
		if strings.Contains(err.Error(), "unknown") {
			err = errOldNode
		}
		return nodeproto.Shared{}, err
	}
	var what nodeproto.Shared
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &what); err != nil {
			return what, err
		}
	}
	have.at, have.what = time.Now(), what
	return what, nil
}

func (a *api) getClientFiles(w http.ResponseWriter, r *http.Request) error {
	s, err := a.contentServer(r, permFileRead)
	if err != nil {
		return err
	}
	out := clientFiles{Shared: nodeproto.Shared{KeptBack: []string{}}}
	if err := a.pool.QueryRow(r.Context(), "SELECT share_files FROM servers WHERE id = $1", s.ID).Scan(&out.On); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) putClientFiles(w http.ResponseWriter, r *http.Request) error {
	s, err := a.contentServer(r, permFileWrite)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		On bool `json:"on"`
	}](w, r)
	if !ok {
		return nil
	}
	ctx, me := r.Context(), caller(r).UserID
	out := clientFiles{On: in.On, Shared: nodeproto.Shared{KeptBack: []string{}}}
	if in.On {
		// Made now, so that whoever switches it on sees what players get and what is kept back.
		patient(w, 3*time.Minute)
		if out.Shared, err = a.packFiles(ctx, s, me, true); err != nil {
			return err
		}
	}
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE servers SET share_files = $2 WHERE id = $1", s.ID, in.On); err != nil {
			return err
		}
		return audit(ctx, tx, me, "server.client_files", s.ID, map[string]any{"on": in.On})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) downloadClientFiles(w http.ResponseWriter, r *http.Request) error {
	p, err := a.playableBy(r)
	if err != nil {
		return err
	}
	if !p.MayJoin {
		return errForbidden
	}
	if !p.Files || !extensions[p.Loader].players() {
		return httpx.ErrNotFound
	}
	patient(w, 3*time.Minute)
	if _, err := a.packFiles(r.Context(), p.server(), caller(r).UserID, false); err != nil {
		return err
	}
	return a.passOn(w, r, p.server(), nodeproto.FileSend, clientZip)
}

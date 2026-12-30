package main

// Snapshots stay on the node. ModKitsu says when and how many, and passes a download
// through; it keeps no copy and no list of its own.

import (
	"net/http"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

func checkSnapshots(s *nodeproto.SnapshotRule) error {
	if s != nil && (s.EveryHours < 0 || s.EveryHours > 24*31 || s.Keep < 1 || s.Keep > 100 || s.From.IsZero()) {
		return httpx.Invalid("invalid_snapshots", "every_hours is 0 to 744, keep is 1 to 100, and from says when the first one is made")
	}
	return nil
}

// snapshotOp asks the node; the answer comes at once, also for what takes longer.
func (a *api) snapshotOp(r *http.Request, s gameServer, op nodeproto.SnapshotOp) (nodeproto.Result, error) {
	op.ID = s.ID
	res, err := a.ask(r.Context(), s.NodeID, caller(r).UserID, nodeproto.Snapshots, op, 20*time.Second)
	if err == nil && res.Error != "" {
		err = &httpx.Error{Status: http.StatusUnprocessableEntity, Code: "snapshot_error", Detail: clip(res.Error, 500)}
	}
	return res, err
}

func (a *api) listSnapshots(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permSnapshot)
	if err != nil {
		return err
	}
	res, err := a.snapshotOp(r, s, nodeproto.SnapshotOp{Op: "list"})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, res.Data)
	return nil
}

func (a *api) makeSnapshot(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permSnapshot)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		WorldsOnly bool `json:"worlds_only"`
	}](w, r)
	if !ok {
		return nil
	}
	if err := a.note(r.Context(), caller(r).UserID, s.ID, "snapshot.make", nil); err != nil {
		return err
	}
	if _, err := a.snapshotOp(r, s, nodeproto.SnapshotOp{Op: "make", WorldsOnly: in.WorldsOnly}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

func (a *api) restoreSnapshot(w http.ResponseWriter, r *http.Request) error {
	return a.withSnapshot(w, r, permSnapshotRestore, "restore", http.StatusAccepted)
}

func (a *api) deleteSnapshot(w http.ResponseWriter, r *http.Request) error {
	return a.withSnapshot(w, r, permSnapshotDelete, "delete", http.StatusNoContent)
}

func (a *api) withSnapshot(w http.ResponseWriter, r *http.Request, need, op string, status int) error {
	s, err := a.myServer(r, need)
	if err != nil {
		return err
	}
	if err := secured(r); err != nil {
		return err
	}
	name := r.PathValue("name")
	if err := a.note(r.Context(), caller(r).UserID, s.ID, "snapshot."+op, map[string]string{"name": clip(name, 60)}); err != nil {
		return err
	}
	if _, err := a.snapshotOp(r, s, nodeproto.SnapshotOp{Op: op, Name: name}); err != nil {
		return err
	}
	w.WriteHeader(status)
	return nil
}

func (a *api) downloadSnapshot(w http.ResponseWriter, r *http.Request) error {
	return a.download(w, r, permSnapshotDownload, nodeproto.SnapshotSend, r.PathValue("name"))
}

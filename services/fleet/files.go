package main

// The file manager. Listings and changes are commands to the node; contents
// stream through and are never kept here.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const (
	maxUpload = 2 << 30
	fileWait  = 10 * time.Minute // compressing a world takes a while
	stall     = time.Minute      // a transfer that moves nothing this long is over
)

// carry is one file on its way between a reader of the dashboard and a node.
type carry struct {
	upload bool
	body   chan carried // what the other side of the transfer is given
	done   chan error   // closed by whoever copied it
}

type carried struct {
	r    io.Reader
	w    http.ResponseWriter
	size int64
}

func fileError(message string) error {
	return &httpx.Error{Status: http.StatusUnprocessableEntity, Code: "file_error", Detail: clip(message, 500)}
}

// patient lets an answer take as long as the node needs.
func patient(w http.ResponseWriter, d time.Duration) {
	c := http.NewResponseController(w)
	_ = c.SetWriteDeadline(time.Now().Add(d))
}

// copyStream copies as long as bytes keep moving, however long that is.
func copyStream(w http.ResponseWriter, out io.Writer, deadlines *http.ResponseController, in io.Reader) error {
	buf := make([]byte, 64<<10)
	for {
		_ = deadlines.SetReadDeadline(time.Now().Add(stall))
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(stall))
		n, err := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (a *api) listFiles(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permFileRead)
	if err != nil {
		return err
	}
	patient(w, fileWait)
	res, err := a.ask(r.Context(), s.NodeID, caller(r).UserID, nodeproto.Files,
		nodeproto.FileOp{ID: s.ID, Op: "list", Path: r.URL.Query().Get("path")}, time.Minute)
	if err != nil {
		return err
	}
	if res.Error != "" {
		return fileError(res.Error)
	}
	items := res.Data
	if len(items) == 0 {
		items = json.RawMessage("[]")
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

// note records who changed which file.
func (a *api) note(ctx context.Context, actor, server uuid.UUID, action string, data any) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error { return audit(ctx, tx, actor, action, server, data) })
}

func (a *api) changeFiles(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permFileWrite)
	if err != nil {
		return err
	}
	op, ok := httpx.DecodeJSON[nodeproto.FileOp](w, r)
	if !ok {
		return nil
	}
	if !slices.Contains([]string{"mkdir", "rename", "copy", "delete", "zip", "unzip"}, op.Op) || len(op.Paths) > 1000 {
		return httpx.Invalid("invalid_operation", "op is mkdir, rename, copy, delete, zip or unzip, on at most 1000 names")
	}
	op.ID = s.ID
	if err := a.note(r.Context(), caller(r).UserID, s.ID, "file."+op.Op, op); err != nil {
		return err
	}
	patient(w, fileWait+time.Minute)
	res, err := a.ask(r.Context(), s.NodeID, caller(r).UserID, nodeproto.Files, op, fileWait)
	if err != nil {
		return err
	}
	if res.Error != "" {
		return fileError(res.Error)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// start registers a transfer and asks the node to make its half of it.
func (a *api) start(r *http.Request, s gameServer, kind, path string) (c *carry, answer <-chan nodeproto.Result, done func(), err error) {
	token := rand.Text()
	c = &carry{upload: kind == nodeproto.FileReceive, body: make(chan carried), done: make(chan error, 1)}
	a.hub.mu.Lock()
	a.hub.carried[token] = c
	a.hub.mu.Unlock()
	forget := func() {
		a.hub.mu.Lock()
		defer a.hub.mu.Unlock()
		delete(a.hub.carried, token)
	}
	answer, finished, err := a.request(r.Context(), s.NodeID, caller(r).UserID, kind,
		nodeproto.Transfer{ID: s.ID, Path: path, Token: token}, fileWait)
	if err != nil {
		forget()
		return nil, nil, nil, err
	}
	return c, answer, func() { forget(); finished() }, nil
}

func (a *api) downloadFile(w http.ResponseWriter, r *http.Request) error {
	return a.download(w, r, permFileRead, nodeproto.FileSend, r.URL.Query().Get("path"))
}

// download passes what the node sends on to the reader.
func (a *api) download(w http.ResponseWriter, r *http.Request, need, kind, path string) error {
	s, err := a.myServer(r, need)
	if err != nil {
		return err
	}
	action := map[string]string{nodeproto.FileSend: "file.download", nodeproto.SnapshotSend: "snapshot.download"}[kind]
	if err := a.note(r.Context(), caller(r).UserID, s.ID, action, map[string]string{"path": clip(path, 500)}); err != nil {
		return err
	}
	return a.passOn(w, r, s, kind, path)
}

// passOn asks the node for a file and hands it to whoever may have it.
func (a *api) passOn(w http.ResponseWriter, r *http.Request, s gameServer, kind, path string) error {
	c, answer, done, err := a.start(r, s, kind, path)
	if err != nil {
		return err
	}
	defer done()
	patient(w, 2*time.Minute)
	select {
	case in := <-c.body:
		// Sent as a file to keep, so that nothing in it runs as part of this site.
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if in.size >= 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(in.size, 10))
		}
		w.WriteHeader(http.StatusOK)
		c.done <- copyStream(w, w, http.NewResponseController(in.w), in.r)
		return nil
	case res := <-answer:
		return fileError(res.Error)
	case <-time.After(time.Minute):
		return errTimeout
	case <-r.Context().Done():
		return nil
	}
}

func (a *api) uploadFile(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permFileWrite)
	if err != nil {
		return err
	}
	if r.ContentLength > maxUpload {
		return httpx.Invalid("file_too_large", "a file of at most 2 GB")
	}
	if err := a.note(r.Context(), caller(r).UserID, s.ID, "file.upload", map[string]string{"path": r.URL.Query().Get("path")}); err != nil {
		return err
	}
	c, answer, done, err := a.start(r, s, nodeproto.FileReceive, r.URL.Query().Get("path"))
	if err != nil {
		return err
	}
	defer done()
	patient(w, 2*time.Minute)
	timeout := time.After(time.Minute)
	for offered := c.body; ; {
		select {
		case offered <- carried{r: http.MaxBytesReader(w, r.Body, maxUpload), w: w, size: r.ContentLength}:
			// The node takes it now; its answer says whether it is written.
			offered, timeout = nil, nil
			if err := <-c.done; err != nil {
				return fileError("the upload was interrupted")
			}
			patient(w, 2*time.Minute)
		case res := <-answer:
			if res.Error != "" {
				return fileError(res.Error)
			}
			w.WriteHeader(http.StatusNoContent)
			return nil
		case <-timeout:
			return errTimeout
		case <-r.Context().Done():
			return nil
		}
	}
}

// take returns the transfer of a token, once.
func (a *api) take(r *http.Request, upload bool) (*carry, error) {
	a.hub.mu.Lock()
	defer a.hub.mu.Unlock()
	token := r.PathValue("token")
	c := a.hub.carried[token]
	if c == nil || c.upload != upload {
		return nil, httpx.ErrNotFound
	}
	delete(a.hub.carried, token)
	return c, nil
}

// agentFetch hands the node what a reader is uploading.
func (a *api) agentFetch(w http.ResponseWriter, r *http.Request) error {
	c, err := a.take(r, true)
	if err != nil {
		return err
	}
	select {
	case in := <-c.body:
		w.Header().Set("Content-Type", "application/octet-stream")
		if in.size >= 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(in.size, 10))
		}
		err := copyStream(w, w, http.NewResponseController(in.w), in.r)
		c.done <- err
		if err != nil {
			// A cut file must not look whole.
			panic(http.ErrAbortHandler)
		}
		return nil
	case <-time.After(time.Minute):
		return errTimeout
	case <-r.Context().Done():
		return nil
	}
}

// agentSend takes from the node what a reader is downloading.
func (a *api) agentSend(w http.ResponseWriter, r *http.Request) error {
	c, err := a.take(r, false)
	if err != nil {
		return err
	}
	patient(w, time.Minute)
	select {
	case c.body <- carried{r: r.Body, w: w, size: r.ContentLength}:
		if err := <-c.done; err != nil {
			return fileError("the download was interrupted")
		}
		patient(w, time.Minute)
		w.WriteHeader(http.StatusNoContent)
		return nil
	case <-time.After(time.Minute):
		return errTimeout
	case <-r.Context().Done():
		return nil
	}
}

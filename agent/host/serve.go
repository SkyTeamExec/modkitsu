package host

// The helper runs as root and the agent does not. Between them is a unix socket
// that takes these operations and nothing else.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// Node is the machine as the agent sees it: Host itself, or Remote.
type Node interface {
	Runtimes() []string
	Apply(context.Context, nodeproto.Apply) error
	Power(context.Context, nodeproto.Power) error
	Delete(context.Context, uuid.UUID) error
	States(context.Context) ([]nodeproto.ServerState, error)
	Send(uuid.UUID, string) error
	Files(context.Context, nodeproto.FileOp) (any, error)
	ReadFile(ctx context.Context, server uuid.UUID, path string, send func(int64, io.Reader) error) error
	WriteFile(ctx context.Context, server uuid.UUID, path string, r io.Reader) error
	Snapshots(context.Context, nodeproto.SnapshotOp) (any, error)
	ReadSnapshot(ctx context.Context, server uuid.UUID, name string, send func(int64, io.Reader) error) error
	// Logs writes the last lines of a server and then new ones, until ctx ends.
	Logs(ctx context.Context, server uuid.UUID, line func(string)) error
}

// Do carries out one command of ModKitsu. Kinds it does not know are refused.
func Do(ctx context.Context, n Node, c nodeproto.Command) (any, error) {
	switch c.Kind {
	case nodeproto.ServerApply:
		var a nodeproto.Apply
		if err := json.Unmarshal(c.Payload, &a); err != nil {
			return nil, err
		}
		return nil, n.Apply(ctx, a)
	case nodeproto.ServerConsole:
		var in nodeproto.Console
		if err := json.Unmarshal(c.Payload, &in); err != nil {
			return nil, err
		}
		return nil, n.Send(in.ID, in.Line)
	case nodeproto.Files:
		var op nodeproto.FileOp
		if err := json.Unmarshal(c.Payload, &op); err != nil {
			return nil, err
		}
		return n.Files(ctx, op)
	case nodeproto.Snapshots:
		var op nodeproto.SnapshotOp
		if err := json.Unmarshal(c.Payload, &op); err != nil {
			return nil, err
		}
		return n.Snapshots(ctx, op)
	case nodeproto.ServerPower, nodeproto.ServerDelete:
		var p nodeproto.Power
		if err := json.Unmarshal(c.Payload, &p); err != nil {
			return nil, err
		}
		if c.Kind == nodeproto.ServerDelete {
			return nil, n.Delete(ctx, p.ID)
		}
		return nil, n.Power(ctx, p)
	}
	return nil, errors.New("this agent does not know the command; update it")
}

// Handler serves n to the agent.
func Handler(n Node) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /command", func(w http.ResponseWriter, r *http.Request) {
		var c nodeproto.Command
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&c); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// A change is finished even if the agent goes away half way.
		out, err := Do(context.WithoutCancel(r.Context()), n, c)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		} else if out != nil {
			_ = json.NewEncoder(w).Encode(out)
		}
	})
	mux.HandleFunc("GET /logs", func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.URL.Query().Get("id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		out := http.NewResponseController(w)
		if err := n.Logs(r.Context(), id, func(l string) {
			_, _ = io.WriteString(w, l+"\n")
			_ = out.Flush()
		}); err != nil && r.Context().Err() == nil {
			slog.Warn("console", "server", id, "error", err)
		}
	})
	for at, read := range map[string]func(context.Context, uuid.UUID, string, func(int64, io.Reader) error) error{
		"GET /file": n.ReadFile, "GET /snapshot": n.ReadSnapshot} {
		mux.HandleFunc(at, func(w http.ResponseWriter, r *http.Request) {
			id, _ := uuid.Parse(r.URL.Query().Get("id"))
			if err := read(r.Context(), id, r.URL.Query().Get("path"), func(size int64, body io.Reader) error {
				w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
				_, err := io.Copy(w, body)
				return err
			}); err != nil {
				http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			}
		})
	}
	mux.HandleFunc("PUT /file", func(w http.ResponseWriter, r *http.Request) {
		id, _ := uuid.Parse(r.URL.Query().Get("id"))
		if err := n.WriteFile(r.Context(), id, r.URL.Query().Get("path"), r.Body); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		}
	})
	mux.HandleFunc("GET /node", func(w http.ResponseWriter, r *http.Request) {
		servers, err := n.States(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(nodeInfo{n.Runtimes(), servers})
	})
	return mux
}

type nodeInfo struct {
	Runtimes []string                `json:"runtimes"`
	Servers  []nodeproto.ServerState `json:"servers"`
}

// Remote is the helper at the other end of socket.
type Remote struct{ client *http.Client }

// Dial returns the helper listening at socket.
func Dial(socket string) Remote { return Remote{Socket(socket)} }

// Socket is an HTTP client whose every request goes to socket.
func Socket(socket string) *http.Client {
	return &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}}}
}

func (r Remote) call(ctx context.Context, method, path string, in, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://helper"+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	res, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return errors.New(string(bytes.TrimSpace(body)))
	}
	if out == nil || len(body) == 0 {
		return nil
	}
	return json.Unmarshal(body, out)
}

func (r Remote) command(ctx context.Context, kind string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return r.call(ctx, http.MethodPost, "/command", nodeproto.Command{Kind: kind, Payload: b}, nil)
}

func (r Remote) info() (out nodeInfo, err error) {
	err = r.call(context.Background(), http.MethodGet, "/node", nil, &out)
	return out, err
}

// Runtimes implements Node.
func (r Remote) Runtimes() []string {
	i, _ := r.info()
	return i.Runtimes
}

// Apply implements Node.
func (r Remote) Apply(ctx context.Context, a nodeproto.Apply) error {
	return r.command(ctx, nodeproto.ServerApply, a)
}

// Power implements Node.
func (r Remote) Power(ctx context.Context, p nodeproto.Power) error {
	return r.command(ctx, nodeproto.ServerPower, p)
}

// Delete implements Node.
func (r Remote) Delete(ctx context.Context, id uuid.UUID) error {
	return r.command(ctx, nodeproto.ServerDelete, nodeproto.Power{ID: id})
}

// Send implements Node.
func (r Remote) Send(id uuid.UUID, line string) error {
	return r.command(context.Background(), nodeproto.ServerConsole, nodeproto.Console{ID: id, Line: line})
}

// Logs implements Node.
func (r Remote) Logs(ctx context.Context, id uuid.UUID, line func(string)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://helper/logs?id="+id.String(), nil)
	if err != nil {
		return err
	}
	res, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	return scan(res.Body, line)
}

// scan calls line for each line, cutting the absurdly long ones.
func scan(r io.Reader, line func(string)) error {
	s := bufio.NewReaderSize(r, 16<<10)
	for {
		b, more, err := s.ReadLine()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		line(strings.ToValidUTF8(string(b), "?"))
		for more && err == nil {
			_, more, err = s.ReadLine() // the rest is dropped
		}
	}
}

// Files implements Node.
func (r Remote) Files(ctx context.Context, op nodeproto.FileOp) (any, error) {
	return r.ask(ctx, nodeproto.Files, op)
}

// Snapshots implements Node.
func (r Remote) Snapshots(ctx context.Context, op nodeproto.SnapshotOp) (any, error) {
	return r.ask(ctx, nodeproto.Snapshots, op)
}

// ask is a command with an answer.
func (r Remote) ask(ctx context.Context, kind string, payload any) (any, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	var out json.RawMessage
	err = r.call(ctx, http.MethodPost, "/command", nodeproto.Command{Kind: kind, Payload: b}, &out)
	if len(out) == 0 {
		return nil, err
	}
	return out, err
}

func (r Remote) file(ctx context.Context, method, what string, id uuid.UUID, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://helper/"+what+"?"+url.Values{"id": {id.String()}, "path": {path}}.Encode(), body)
	if err != nil {
		return nil, err
	}
	res, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		defer func() { _ = res.Body.Close() }()
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, errors.New(string(bytes.TrimSpace(msg)))
	}
	return res, nil
}

// ReadFile implements Node.
func (r Remote) ReadFile(ctx context.Context, id uuid.UUID, path string, send func(int64, io.Reader) error) error {
	return r.read(ctx, "file", id, path, send)
}

// ReadSnapshot implements Node.
func (r Remote) ReadSnapshot(ctx context.Context, id uuid.UUID, name string, send func(int64, io.Reader) error) error {
	return r.read(ctx, "snapshot", id, name, send)
}

func (r Remote) read(ctx context.Context, what string, id uuid.UUID, path string, send func(int64, io.Reader) error) error {
	res, err := r.file(ctx, http.MethodGet, what, id, path, nil)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	return send(res.ContentLength, res.Body)
}

// WriteFile implements Node.
func (r Remote) WriteFile(ctx context.Context, id uuid.UUID, path string, body io.Reader) error {
	res, err := r.file(ctx, http.MethodPut, "file", id, path, body)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// States implements Node.
func (r Remote) States(ctx context.Context) (s []nodeproto.ServerState, err error) {
	var out nodeInfo
	err = r.call(ctx, http.MethodGet, "/node", nil, &out)
	return out.Servers, err
}

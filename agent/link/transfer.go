package link

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// Files is where transfers read from and write to.
type Files interface {
	ReadFile(ctx context.Context, server uuid.UUID, path string, send func(int64, io.Reader) error) error
	ReadSnapshot(ctx context.Context, server uuid.UUID, name string, send func(int64, io.Reader) error) error
	WriteFile(ctx context.Context, server uuid.UUID, path string, r io.Reader) error
}

// transfer carries one file between this node and ModKitsu, always as a request
// the node makes.
func (c *Client) transfer(ctx context.Context, cmd nodeproto.Command) error {
	var t nodeproto.Transfer
	if err := json.Unmarshal(cmd.Payload, &t); err != nil {
		return err
	}
	address := c.State.URL + "/v1/agent/transfers/" + t.Token
	do := func(method string, size int64, body io.Reader) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, method, address, body)
		if err != nil {
			return nil, err
		}
		if body != nil {
			req.ContentLength = size
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		if res.StatusCode >= 300 {
			_ = res.Body.Close()
			return nil, errors.New("ModKitsu refused the transfer: " + res.Status)
		}
		return res, nil
	}
	if cmd.Kind != nodeproto.FileReceive {
		read := c.Files.ReadFile
		if cmd.Kind == nodeproto.SnapshotSend {
			read = c.Files.ReadSnapshot
		}
		return read(ctx, t.ID, t.Path, func(size int64, r io.Reader) error {
			res, err := do(http.MethodPut, size, io.NopCloser(r))
			if err != nil {
				return err
			}
			return res.Body.Close()
		})
	}
	res, err := do(http.MethodGet, 0, nil)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	return c.Files.WriteFile(ctx, t.ID, t.Path, res.Body)
}

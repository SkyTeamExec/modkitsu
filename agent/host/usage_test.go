package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// A server over its storage gets no new files until somebody makes room.
func TestStorageOfAServer(t *testing.T) {
	h, id := Host{Root: t.TempDir(), User: true}, uuid.New()
	for _, d := range []string{h.dir(id), filepath.Dir(h.spec(id))} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := json.Marshal(nodeproto.Server{ID: id, DiskMB: 1})
	if err := os.WriteFile(h.spec(id), b, 0o600); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(h.dir(id), "world")
	if err := os.WriteFile(big, make([]byte, 3<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	folders.Store(id, measured{3, time.Now().Add(time.Minute)})
	if err := h.WriteFile(t.Context(), id, "more", strings.NewReader("x")); err == nil || !strings.Contains(err.Error(), "storage") {
		t.Fatalf("written: %v", err)
	}
	if _, err := h.Files(t.Context(), nodeproto.FileOp{ID: id, Op: "copy", Path: "world", To: "again"}); err == nil {
		t.Fatal("copied")
	}
	if _, err := h.Files(t.Context(), nodeproto.FileOp{ID: id, Op: "delete", Paths: []string{"world"}}); err != nil {
		t.Fatal(err)
	}
	if err := h.WriteFile(t.Context(), id, "more", strings.NewReader("x")); err != nil {
		t.Fatalf("there is room again: %v", err)
	}
}

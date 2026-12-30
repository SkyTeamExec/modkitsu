package main

// The installer and the agent it installs.

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/UnknowUser0/modkitsu/agent/update"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

//go:embed agent.sh
var installer []byte

var agentBuilds = []string{"modkitsu-agent-linux-amd64", "modkitsu-agent-linux-arm64"}

func (a *api) getInstaller(w http.ResponseWriter, _ *http.Request) error {
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	_, err := w.Write(installer)
	return err
}

// getAgent serves a build of the agent, or its hash at <name>.sha256.
func (a *api) getAgent(w http.ResponseWriter, r *http.Request) error {
	if r.PathValue("file") == "release.json" {
		b, err := update.Available(a.agentDir)
		if err != nil {
			slog.ErrorContext(r.Context(), "the release of the agent is not offered", "error", err)
		}
		if b == nil {
			return httpx.ErrNotFound
		}
		w.Header().Set("Content-Type", "application/json")
		_, err = w.Write(b)
		return err
	}
	name, hashOnly := strings.CutSuffix(r.PathValue("file"), ".sha256")
	if !slices.Contains(agentBuilds, name) {
		return httpx.ErrNotFound
	}
	f, err := os.Open(filepath.Join(a.agentDir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if hashOnly {
		sum := sha256.New()
		if _, err := io.Copy(sum, f); err != nil {
			return err
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, err = w.Write([]byte(hex.EncodeToString(sum.Sum(nil))))
		return err
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, name, time.Time{}, f)
	return nil
}

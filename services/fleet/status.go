package main

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

type relayStatus struct {
	Country string `json:"country"`
	Online  bool   `json:"online"`
}

// status is for the public status page: whether each relay is up, and roughly where it is.
// No name, address or load.
func (a *api) status(w http.ResponseWriter, r *http.Request) error {
	rows, _ := a.pool.Query(r.Context(), "SELECT id, country FROM relays WHERE sign_key IS NOT NULL OR token IS NOT NULL ORDER BY country, created_at LIMIT 200")
	type row struct {
		ID      uuid.UUID
		Country string
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		return err
	}
	items := []relayStatus{}
	a.hub.mu.Lock()
	for _, one := range found {
		items = append(items, relayStatus{Country: one.Country, Online: a.hub.relays.links[one.ID] != nil})
	}
	a.hub.mu.Unlock()
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"relays": items})
	return nil
}

package main

import (
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

var seasons = []string{"none", "snow", "spring", "summer", "autumn"}

type season struct {
	Season string `json:"season"`
}

func (a *api) getSeason(w http.ResponseWriter, r *http.Request) error {
	var s season
	if err := a.pool.QueryRow(r.Context(), "SELECT name FROM season").Scan(&s.Season); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, s)
	return nil
}

func (a *api) putSeason(w http.ResponseWriter, r *http.Request) error {
	s, ok := httpx.DecodeJSON[season](w, r)
	if !ok {
		return nil
	}
	if !slices.Contains(seasons, s.Season) {
		return httpx.Invalid("invalid_season", "season must be none, snow, spring, summer or autumn")
	}
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), "UPDATE season SET name = $1", s.Season); err != nil {
			return err
		}
		return auditTag(r, tx, "season.update", s.Season)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, s)
	return nil
}

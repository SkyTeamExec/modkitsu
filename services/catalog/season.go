package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

var seasons = []string{"none", "snow", "lunar", "spring", "summer", "autumn", "halloween", "newyear", "ramadan", "earth", "minecraft", "anniversary"}

// rank says which period wins a day that several hold: a short festival, then Ramadan, then the season of the
// year. Two of one rank cannot share a day.
var rank = map[string]int{"ramadan": 1, "lunar": 2, "halloween": 2, "newyear": 2, "earth": 2, "minecraft": 2, "anniversary": 2}

// period is when a season is on by itself: MM-DD, both days included.
type period struct {
	Season string `json:"season"`
	Starts string `json:"starts"`
	Ends   string `json:"ends"`
}

func (p period) holds(day string) bool {
	if p.Starts <= p.Ends {
		return p.Starts <= day && day <= p.Ends
	}
	return day >= p.Starts || day <= p.Ends // over the new year
}

type season struct {
	// Season is what the pages wear now.
	Season string `json:"season"`
	// Chosen is worn while the schedule is off.
	Chosen    string   `json:"chosen"`
	Scheduled bool     `json:"scheduled"`
	Periods   []period `json:"periods"`
}

const seasonColumns = "name, scheduled, periods"

func scanSeason(row pgx.Row, now time.Time) (s season, err error) {
	err = row.Scan(&s.Chosen, &s.Scheduled, &s.Periods)
	s.Season = s.Chosen
	if s.Scheduled {
		s.Season = seasonOn(s.Periods, now)
	}
	return s, err
}

func seasonOn(periods []period, now time.Time) string {
	day := now.UTC().Format("01-02")
	on := "none"
	for _, p := range periods {
		if p.holds(day) && (on == "none" || rank[p.Season] > rank[on]) {
			on = p.Season
		}
	}
	return on
}

func validPeriods(periods []period) error {
	for i, p := range periods {
		if p.Season == "none" || !slices.Contains(seasons, p.Season) {
			return httpx.Invalid("invalid_season", "a period is for snow, lunar, spring, summer, autumn, halloween, newyear, ramadan, earth, minecraft or anniversary")
		}
		for _, day := range []string{p.Starts, p.Ends} {
			// A leap year, so that the 29th of February is a day.
			if _, err := time.Parse(time.DateOnly, "2024-"+day); err != nil {
				return httpx.Invalid("invalid_period", "write the first and the last day of "+p.Season+" as a month and a day that exist")
			}
		}
		for _, q := range periods[:i] {
			if q.Season == p.Season {
				return httpx.Invalid("invalid_period", p.Season+" has two periods")
			}
			if rank[p.Season] == rank[q.Season] && (p.holds(q.Starts) || q.holds(p.Starts)) {
				return httpx.Invalid("invalid_period", "the periods of "+q.Season+" and "+p.Season+" overlap")
			}
		}
	}
	return nil
}

func (a *api) getSeason(w http.ResponseWriter, r *http.Request) error {
	s, err := scanSeason(a.pool.QueryRow(r.Context(), "SELECT "+seasonColumns+" FROM season"), time.Now())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, s)
	return nil
}

// patchSeason changes what the body names and leaves the rest.
func (a *api) patchSeason(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Chosen    *string   `json:"chosen"`
		Scheduled *bool     `json:"scheduled"`
		Periods   *[]period `json:"periods"`
	}](w, r)
	if !ok {
		return nil
	}
	if in.Chosen != nil && !slices.Contains(seasons, *in.Chosen) {
		return httpx.Invalid("invalid_season", "chosen must be none, snow, lunar, spring, summer, autumn, halloween, newyear, ramadan, earth, minecraft or anniversary")
	}
	if in.Periods != nil {
		if err := validPeriods(*in.Periods); err != nil {
			return err
		}
	}
	detail, err := json.Marshal(in)
	if err != nil {
		return err
	}
	var s season
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if s, err = scanSeason(tx.QueryRow(r.Context(), `UPDATE season SET name = coalesce($1, name),
			scheduled = coalesce($2, scheduled), periods = coalesce($3, periods) RETURNING `+seasonColumns,
			in.Chosen, in.Scheduled, in.Periods), time.Now()); err != nil {
			return err
		}
		return auditTag(r, tx, "season.update", string(detail))
	})
	if err != nil {
		return err
	}
	event.Tell(r.Context(), event.LiveSeason, nil)
	httpx.WriteJSON(w, http.StatusOK, s)
	return nil
}

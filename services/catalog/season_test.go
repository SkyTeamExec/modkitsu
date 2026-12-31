package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/nats-io/nats.go"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestSeasonOn(t *testing.T) {
	periods := []period{{"snow", "12-01", "01-06"}, {"summer", "06-01", "08-31"}, {"spring", "02-29", "02-29"}}
	for date, want := range map[string]string{
		"2026-11-30": "none", "2026-12-01": "snow", "2026-12-31": "snow", "2027-01-01": "snow", "2027-01-06": "snow",
		"2027-01-07": "none", "2027-06-01": "summer", "2027-08-31": "summer", "2027-09-01": "none",
		"2028-02-29": "spring", "2027-03-01": "none",
	} {
		now, err := time.Parse(time.DateOnly, date)
		if err != nil {
			t.Fatal(err)
		}
		if got := seasonOn(periods, now); got != want {
			t.Errorf("%s: %s, want %s", date, got, want)
		}
	}
	for _, both := range [][]period{
		{{"snow", "12-01", "02-29"}, {"lunar", "02-06", "02-20"}},
		{{"lunar", "02-06", "02-20"}, {"snow", "12-01", "02-29"}},
	} {
		if err := validPeriods(both); err != nil {
			t.Errorf("the Lunar New Year within the winter: %v", err)
		}
		for date, want := range map[string]string{"2027-02-05": "snow", "2027-02-06": "lunar", "2027-02-20": "lunar", "2027-02-21": "snow", "2027-03-01": "none"} {
			now, _ := time.Parse(time.DateOnly, date)
			if got := seasonOn(both, now); got != want {
				t.Errorf("%s: %s, want %s", date, got, want)
			}
		}
	}
	// Halloween lies within the autumn and goes before it, but the two inner ones do not share days.
	fall := []period{{"autumn", "09-01", "11-30"}, {"halloween", "10-18", "10-31"}}
	if err := validPeriods(fall); err != nil {
		t.Errorf("Halloween within the autumn: %v", err)
	}
	for date, want := range map[string]string{"2027-10-17": "autumn", "2027-10-18": "halloween", "2027-10-31": "halloween", "2027-11-01": "autumn"} {
		now, _ := time.Parse(time.DateOnly, date)
		if got := seasonOn(fall, now); got != want {
			t.Errorf("%s: %s, want %s", date, got, want)
		}
	}
	if validPeriods([]period{{"lunar", "10-01", "10-20"}, {"halloween", "10-18", "10-31"}}) == nil {
		t.Error("Halloween and the Lunar New Year on the same days")
	}
	// Ramadan moves through the year: it goes before the season around it, and short festivals go before it.
	moon := []period{{"newyear", "12-27", "01-02"}, {"lunar", "02-06", "02-20"}, {"ramadan", "02-08", "03-12"}, {"snow", "12-01", "02-29"}}
	if err := validPeriods(moon); err != nil {
		t.Errorf("Ramadan over the Lunar New Year: %v", err)
	}
	for date, want := range map[string]string{"2026-12-29": "newyear", "2027-01-03": "snow", "2027-02-07": "lunar", "2027-02-20": "lunar", "2027-02-21": "ramadan", "2027-03-12": "ramadan", "2027-03-13": "none"} {
		now, _ := time.Parse(time.DateOnly, date)
		if got := seasonOn(moon, now); got != want {
			t.Errorf("%s: %s, want %s", date, got, want)
		}
	}
	// Birthdays and Earth Day are a few days that go before the season around them.
	days := []period{{"spring", "03-01", "05-31"}, {"earth", "04-20", "04-22"}, {"minecraft", "05-15", "05-19"}, {"anniversary", "12-25", "12-26"}, {"newyear", "12-27", "01-02"}}
	if err := validPeriods(days); err != nil {
		t.Errorf("birthdays within seasons: %v", err)
	}
	for date, want := range map[string]string{"2027-04-19": "spring", "2027-04-22": "earth", "2027-05-17": "minecraft", "2027-05-20": "spring", "2027-12-25": "anniversary", "2027-12-27": "newyear"} {
		now, _ := time.Parse(time.DateOnly, date)
		if got := seasonOn(days, now); got != want {
			t.Errorf("%s: %s, want %s", date, got, want)
		}
	}
	// The day is that of UTC, whatever clock the server has.
	early := time.Date(2026, 12, 1, 3, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	if got := seasonOn(periods, early); got != "none" {
		t.Errorf("30 November in UTC: %s", got)
	}
}

func TestSeasonIsSetByAdministrators(t *testing.T) {
	a := start(t)
	admin, moderator := svctest.NewCaller(auth.RoleAdmin), svctest.NewCaller(auth.RoleModerator)
	now := func(want string) {
		t.Helper()
		if got := a.want(t, nil, "GET", "/v1/season", "", 200, "").Body["season"]; got != want {
			t.Fatalf("season = %v, want %s", got, want)
		}
	}
	patch := func(body string, status int, code string) {
		t.Helper()
		a.want(t, &admin, "PATCH", "/v1/season", body, status, code)
	}
	nc, err := nats.Connect(a.NATSURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	news, err := nc.SubscribeSync(event.LiveSubject + event.LiveSeason)
	if err != nil {
		t.Fatal(err)
	}
	if err = nc.Flush(); err != nil {
		t.Fatal(err)
	}
	now("none")
	a.want(t, nil, "PATCH", "/v1/season", `{"chosen":"snow"}`, 401, "")
	a.want(t, &moderator, "PATCH", "/v1/season", `{"chosen":"snow"}`, 403, "")
	patch(`{"chosen":"monsoon"}`, 422, "invalid_season")
	now("none")
	for _, s := range []string{"snow", "lunar", "spring", "summer", "autumn", "halloween", "newyear", "ramadan", "earth", "minecraft", "anniversary", "none"} {
		patch(`{"chosen":"`+s+`"}`, 200, "")
		if _, err := news.NextMsg(5 * time.Second); err != nil {
			t.Fatalf("nobody hears of %s: %v", s, err)
		}
		now(s)
	}
	if n := a.Str(t, "SELECT count(*)::text FROM audit_log WHERE action = 'season.update' AND actor_id = $1", admin.ID); n != "12" {
		t.Errorf("%s audit entries, want 12", n)
	}

	// By the date: days around today, so that midnight does not matter.
	day := func(days int) string { return time.Now().UTC().AddDate(0, 0, days).Format("01-02") }
	periods := func(season string, from, to int) string {
		return fmt.Sprintf(`{"periods":[{"season":%q,"starts":%q,"ends":%q}]}`, season, day(from), day(to))
	}
	patch(`{"chosen":"spring"}`, 200, "")
	patch(periods("autumn", -2, 2), 200, "")
	now("spring") // the schedule is off
	patch(`{"scheduled":true}`, 200, "")
	now("autumn")
	patch(periods("autumn", 5, 9), 200, "")
	now("none") // it turned itself off
	patch(`{"scheduled":false}`, 200, "")
	now("spring")

	for _, bad := range []string{
		`[{"season":"snow","starts":"02-30","ends":"03-01"}]`,
		`[{"season":"snow","starts":"","ends":"03-01"}]`,
		`[{"season":"snow","starts":"1-5","ends":"03-01"}]`,
		`[{"season":"snow","starts":"12-01","ends":"03-01"},{"season":"spring","starts":"03-01","ends":"05-31"}]`,
		`[{"season":"summer","starts":"01-05","ends":"01-06"},{"season":"snow","starts":"12-01","ends":"03-01"}]`,
		`[{"season":"snow","starts":"12-01","ends":"12-02"},{"season":"snow","starts":"01-01","ends":"01-02"}]`,
	} {
		patch(`{"periods":`+bad+`}`, 422, "invalid_period")
	}
	patch(`{"periods":[{"season":"none","starts":"12-01","ends":"12-02"}]}`, 422, "invalid_season")
	patch(`{"periods":[]}`, 200, "")
}

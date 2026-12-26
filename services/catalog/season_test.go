package main

import (
	"testing"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestSeasonIsSetByAdministrators(t *testing.T) {
	a := start(t)
	admin, moderator := svctest.NewCaller(auth.RoleAdmin), svctest.NewCaller(auth.RoleModerator)
	now := func(want string) {
		t.Helper()
		if got := a.want(t, nil, "GET", "/v1/season", "", 200, "").Body["season"]; got != want {
			t.Fatalf("season = %v, want %s", got, want)
		}
	}
	now("none")
	a.want(t, nil, "PUT", "/v1/season", `{"season":"snow"}`, 401, "")
	a.want(t, &moderator, "PUT", "/v1/season", `{"season":"snow"}`, 403, "")
	a.want(t, &admin, "PUT", "/v1/season", `{"season":"monsoon"}`, 422, "invalid_season")
	now("none")
	for _, s := range []string{"snow", "spring", "summer", "autumn", "none"} {
		a.want(t, &admin, "PUT", "/v1/season", `{"season":"`+s+`"}`, 200, "")
		now(s)
	}
	if n := a.Str(t, "SELECT count(*)::text FROM audit_log WHERE action = 'season.update' AND actor_id = $1", admin.ID); n != "5" {
		t.Errorf("%s audit entries, want 5", n)
	}
}

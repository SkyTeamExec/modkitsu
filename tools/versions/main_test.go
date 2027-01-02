package main

import "testing"

func TestBump(t *testing.T) {
	was := map[string]entry{"a": {"0.3.1", "same"}, "b": {"0.3.1", "old"}, "c": {"0.3.1", "old"}, "gone": {"1.0.0", "x"}}
	now := map[string]string{"a": "same", "b": "new", "c": "new", "d": "new"}
	got := bump(was, now, map[string]bool{"c": true})
	for name, want := range map[string]string{"a": "0.3.1", "b": "0.3.2", "c": "0.4.0", "d": "0.1.0"} {
		if got[name].Version != want || got[name].Source != now[name] {
			t.Errorf("%s = %+v, want %s", name, got[name], want)
		}
	}
	if _, ok := got["gone"]; ok {
		t.Error("a component that is gone kept its version")
	}
}

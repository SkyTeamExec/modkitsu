package main

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func sum(v []int64) (n int64) {
	for _, x := range v {
		n += x
	}
	return n
}

// Whatever is split, nothing is lost or made, and nobody is off by more than a micro.
func TestSplitProperties(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 20_000 {
		total := r.Int64N(1 << uint(r.IntN(62)+1))
		weights := make([]int64, r.IntN(30)+1)
		var all int64
		for i := range weights {
			weights[i] = r.Int64N(1 << uint(r.IntN(40)+1))
			all += weights[i]
		}
		if all == 0 {
			weights[0], all = 1, 1
		}
		got := split(total, weights)
		if sum(got) != total {
			t.Fatalf("split(%d, %v) = %v: sums to %d", total, weights, got, sum(got))
		}
		for i, part := range got {
			exact := float64(total) * float64(weights[i]) / float64(all)
			if weights[i] == 0 && part != 0 || math.Abs(float64(part)-exact) > 1+exact*1e-12 {
				t.Fatalf("split(%d, %v)[%d] = %d, exact %f", total, weights, i, part, exact)
			}
		}
	}
}

func TestSplit(t *testing.T) {
	for _, c := range []struct {
		total   int64
		weights []int64
		want    []int64
	}{
		{10, []int64{1, 1, 1}, []int64{4, 3, 3}},
		{100, []int64{2, 1}, []int64{67, 33}},
		{5, []int64{0, 7, 0}, []int64{0, 5, 0}},
		{1, []int64{1, 3}, []int64{0, 1}},
		{math.MaxInt64, []int64{math.MaxInt64 - 1, 1}, []int64{math.MaxInt64 - 1, 1}},
	} {
		if got := split(c.total, c.weights); !slices.Equal(got, c.want) {
			t.Errorf("split(%d, %v) = %v, want %v", c.total, c.weights, got, c.want)
		}
	}
}

func TestAllocate(t *testing.T) {
	shares := []projectShares{
		{views: 2, members: []member{{"a", 7000}, {"b", 3000}}},
		{views: 1, members: []member{{"a", 10000}}},
		{views: 1}, // nobody to pay
		{views: 1, members: []member{{"c", 4000}}}, // the rest of the shares has no holder
	}
	users, platform := allocate(1_000_003, 8000, shares)
	var paid int64
	for _, v := range users {
		paid += v
	}
	// The pool of 800002 is split 320001, 160001, 160000, 160000.
	if users["a"] != 224001+160001 || users["b"] != 96000 || users["c"] != 64000 || paid+platform != 1_000_003 {
		t.Fatalf("users %v platform %d", users, platform)
	}
}

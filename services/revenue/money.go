package main

import (
	"cmp"
	"math/bits"
	"slices"
)

type member struct {
	id  string
	bps int64
}

type projectShares struct {
	views   int64
	members []member
}

// mulDiv is floor(a*b/c) without overflow, and the remainder; b <= c.
func mulDiv(a, b, c int64) (int64, uint64) {
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	q, r := bits.Div64(hi, lo, uint64(c))
	return int64(q), r
}

// split divides total in proportion to weights, which must add up to more than
// zero. Nothing is lost or made: what rounding down leaves goes a micro each to
// the largest remainders, ties to the earlier one.
func split(total int64, weights []int64) []int64 {
	var all int64
	for _, w := range weights {
		all += w
	}
	out := make([]int64, len(weights))
	rest := make([]uint64, len(weights))
	order := make([]int, len(weights))
	left := total
	for i, w := range weights {
		out[i], rest[i] = mulDiv(total, w, all)
		order[i] = i
		left -= out[i]
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(rest[b], rest[a]) })
	for _, i := range order[:left] {
		out[i]++
	}
	return out
}

const whole = 10_000 // basis points

// allocate divides the net revenue of a period: creatorBps of it among the
// projects by their views, each project's part among its members by their
// shares. platform is everything else, so the two add up to net. What has
// nobody to go to stays with the platform.
func allocate(net, creatorBps int64, projects []projectShares) (users map[string]int64, platform int64) {
	pool, _ := mulDiv(net, creatorBps, whole)
	views := make([]int64, len(projects))
	for i, p := range projects {
		views[i] = p.views
	}
	users, platform = map[string]int64{}, net
	for i, part := range split(pool, views) {
		weights := make([]int64, 0, len(projects[i].members)+1)
		unheld := int64(whole)
		for _, m := range projects[i].members {
			weights = append(weights, m.bps)
			unheld -= m.bps
		}
		// Shares of nobody stay out of the members' pockets.
		for n, amount := range split(part, append(weights, unheld))[:len(projects[i].members)] {
			users[projects[i].members[n].id] += amount
			platform -= amount
		}
	}
	return users, platform
}

package main

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// A server tells how much it carried since it started; the graph is of how fast that goes.
func TestTrafficOfAServer(t *testing.T) {
	m, id, at := newMetrics(), uuid.New(), time.Now()
	for i, total := range []int64{5000, 7000, 100, 300} { // it started again after the second
		m.add(id, sample{At: at.Add(time.Duration(i) * 20 * time.Second), ReceivedTotal: &total, SentTotal: new(2 * total)})
	}
	m.add(id, sample{At: at.Add(80 * time.Second)}) // stopped
	for i, want := range []int64{0, 100, 0, 10, 0} {
		if got := m.last(id)[i]; got.ReceivedBytes != want || got.SentBytes != 2*want {
			t.Errorf("sample %d: %d received and %d sent a second, want %d", i, got.ReceivedBytes, got.SentBytes, want)
		}
	}
}

package main

import (
	"cmp"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	sampleEvery = 10 * time.Second
	samplesKept = time.Hour
)

type sample struct {
	At            time.Time `json:"at"`
	CPU           float64   `json:"cpu_percent"`
	MemoryMB      int       `json:"memory_mb"`
	ReceivedBytes int64     `json:"received_bytes"` // per second
	SentBytes     int64     `json:"sent_bytes"`     // per second
	ReadBytes     int64     `json:"read_bytes"`     // per second
	WrittenBytes  int64     `json:"written_bytes"`  // per second
	DiskMB        int       `json:"disk_mb"`        // in use
	// Since a server started, if its machine counts that. How fast it goes comes from two of them.
	ReceivedTotal *int64 `json:"received_total,omitempty"`
	SentTotal     *int64 `json:"sent_total,omitempty"`
}

// metrics is the last hour of every node and server, by id.
// ponytail: in memory, so a restart of fleet starts the graphs over; ClickHouse
// when longer histories come (phase 2).
type metrics struct {
	mu sync.Mutex
	of map[uuid.UUID][]sample
}

func newMetrics() *metrics { return &metrics{of: map[uuid.UUID][]sample{}} }

// add keeps s and returns it, or nil while the last one is too new.
func (m *metrics) add(id uuid.UUID, s sample) *sample {
	m.mu.Lock()
	defer m.mu.Unlock()
	have := m.of[id]
	if n := len(have); n > 0 && s.At.Sub(have[n-1].At) < sampleEvery {
		return nil
	} else if n > 0 {
		s.ReceivedBytes = cmp.Or(s.ReceivedBytes, speed(have[n-1], s, func(s sample) *int64 { return s.ReceivedTotal }))
		s.SentBytes = cmp.Or(s.SentBytes, speed(have[n-1], s, func(s sample) *int64 { return s.SentTotal }))
	}
	for len(have) > 0 && s.At.Sub(have[0].At) > samplesKept {
		have = have[1:]
	}
	m.of[id] = append(have, s)
	return &s
}

// speed is per second between two samples; 0 if the server started again in between.
func speed(before, now sample, total func(sample) *int64) int64 {
	a, b := total(before), total(now)
	if a == nil || b == nil || *b < *a {
		return 0
	}
	return int64(float64(*b-*a) / now.At.Sub(before.At).Seconds())
}

func (m *metrics) last(id uuid.UUID) []sample {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]sample{}, m.of[id]...)
}

// prune forgets what stopped reporting, such as a server that was removed.
func (m *metrics) prune(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, have := range m.of {
		if now.Sub(have[len(have)-1].At) > samplesKept {
			delete(m.of, id)
		}
	}
}

func (a *api) serverMetrics(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permConsoleRead)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": a.metrics.last(s.ID), "next_cursor": nil})
	return nil
}

func (a *api) nodeMetrics(w http.ResponseWriter, r *http.Request) error {
	n, err := a.myNode(r)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": a.metrics.last(n.ID), "next_cursor": nil})
	return nil
}

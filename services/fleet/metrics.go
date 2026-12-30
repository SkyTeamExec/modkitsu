package main

import (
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
	At       time.Time `json:"at"`
	CPU      float64   `json:"cpu_percent"`
	MemoryMB int       `json:"memory_mb"`
	// Traffic is of the machine; a server has none of its own.
	ReceivedBytes int64 `json:"received_bytes"` // per second
	SentBytes     int64 `json:"sent_bytes"`     // per second
	ReadBytes     int64 `json:"read_bytes"`     // per second
	WrittenBytes  int64 `json:"written_bytes"`  // per second
	DiskMB        int   `json:"disk_mb"`        // in use
}

// metrics is the last hour of every node and server, by id.
// ponytail: in memory, so a restart of fleet starts the graphs over; ClickHouse
// when longer histories come (phase 2).
type metrics struct {
	mu sync.Mutex
	of map[uuid.UUID][]sample
}

func newMetrics() *metrics { return &metrics{of: map[uuid.UUID][]sample{}} }

func (m *metrics) add(id uuid.UUID, s sample) {
	m.mu.Lock()
	defer m.mu.Unlock()
	have := m.of[id]
	if n := len(have); n > 0 && s.At.Sub(have[n-1].At) < sampleEvery {
		return
	}
	for len(have) > 0 && s.At.Sub(have[0].At) > samplesKept {
		have = have[1:]
	}
	m.of[id] = append(have, s)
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

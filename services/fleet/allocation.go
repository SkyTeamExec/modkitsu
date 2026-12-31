package main

// What of a node belongs to which server. Memory always does; processor and disk
// only where an amount was set, and servers without one share what is left.

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

type amounts struct {
	MemoryMB   int `json:"memory_mb"`
	CPUPercent int `json:"cpu_percent"`
	DiskMB     int `json:"disk_mb"`
}

// allocation is what the servers of a node were given.
type allocation struct {
	amounts
	// Free is what another server can still be given.
	Free amounts `json:"free"`
}

// taken adds up the servers of a node in SQL. The last sum is the disk that is
// promised and not written to yet, so the machine still counts it as free.
const taken = `coalesce(sum(memory_mb), 0)::int, coalesce(sum(cpu_percent), 0)::int, coalesce(sum(disk_mb), 0)::int,
	coalesce(sum(greatest(disk_mb - disk_used_mb, 0)) FILTER (WHERE disk_mb > 0), 0)::int`

func allocated(given amounts, unwritten int, machine nodeproto.Hello, usage nodeproto.Usage) allocation {
	return allocation{given, amounts{
		MemoryMB:   max(machine.MemoryMB-given.MemoryMB, 0),
		CPUPercent: max(100*machine.CPUs-given.CPUPercent, 0),
		DiskMB:     max(usage.DiskFreeMB-unwritten, 0),
	}}
}

// room refuses what other servers of the node already have. Only a growing
// server is held to it: one that has too much may keep it or shrink.
// It expects the lock of the owner.
func room(ctx context.Context, tx pgx.Tx, was, want gameServer) error {
	var others amounts
	var unwritten int
	var info, used json.RawMessage
	if err := tx.QueryRow(ctx, "SELECT "+taken+` , (SELECT info FROM nodes WHERE id = $1), (SELECT usage FROM nodes WHERE id = $1)
		FROM servers WHERE node_id = $1 AND id <> $2`, want.NodeID, want.ID).
		Scan(&others.MemoryMB, &others.CPUPercent, &others.DiskMB, &unwritten, &info, &used); err != nil {
		return err
	}
	var machine nodeproto.Hello
	var usage *nodeproto.Usage
	if err := json.Unmarshal(info, &machine); err != nil {
		return err
	}
	if used != nil {
		if err := json.Unmarshal(used, &usage); err != nil {
			return err
		}
	}
	free := allocated(others, unwritten, machine, value(usage)).Free
	free.DiskMB += want.DiskUsed // its own files are no longer free, and it may keep them
	switch {
	case want.MemoryMB > max(free.MemoryMB, was.MemoryMB):
		return httpx.Conflict("no_memory", fmt.Sprintf("the other servers of this node leave %d MB of memory", free.MemoryMB))
	case want.CPUPercent > max(free.CPUPercent, was.CPUPercent):
		return httpx.Conflict("no_cpu", fmt.Sprintf("the other servers of this node leave %d%% of processor, where 100%% is one core", free.CPUPercent))
	// A node that said nothing yet has not measured its disk.
	case usage != nil && want.DiskMB > max(free.DiskMB, was.DiskMB):
		return httpx.Conflict("no_disk", fmt.Sprintf("this node has %d MB of disk that is not in use or promised to another server", free.DiskMB))
	}
	return nil
}

func value[T any](p *T) (v T) {
	if p != nil {
		v = *p
	}
	return v
}

// given is what the servers of the node have.
func (a *api) given(ctx context.Context, n *node) error {
	var unwritten int
	var g amounts
	if err := a.pool.QueryRow(ctx, "SELECT "+taken+" FROM servers WHERE node_id = $1", n.ID).
		Scan(&g.MemoryMB, &g.CPUPercent, &g.DiskMB, &unwritten); err != nil {
		return err
	}
	var machine nodeproto.Hello
	var usage *nodeproto.Usage
	_ = json.Unmarshal(n.Info, &machine)
	if n.Usage != nil {
		_ = json.Unmarshal(n.Usage, &usage)
	}
	n.Allocated = allocated(g, unwritten, machine, value(usage))
	return nil
}

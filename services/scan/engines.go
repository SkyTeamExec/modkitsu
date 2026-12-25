package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"
)

// clam streams the file to clamd with INSTREAM.
func (s scanner) clam(ctx context.Context, p string, r *report) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	var d net.Dialer
	c, err := d.DialContext(ctx, "tcp", s.clamd)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		if err := c.SetDeadline(deadline); err != nil {
			return err
		}
	}
	send := func() error {
		if _, err := c.Write([]byte("zINSTREAM\x00")); err != nil {
			return err
		}
		chunk := make([]byte, 64<<10)
		var size [4]byte
		for {
			n, err := f.Read(chunk)
			if n > 0 {
				binary.BigEndian.PutUint32(size[:], uint32(n))
				if _, err := c.Write(size[:]); err != nil {
					return err
				}
				if _, err := c.Write(chunk[:n]); err != nil {
					return err
				}
			}
			if errors.Is(err, io.EOF) {
				_, err = c.Write([]byte{0, 0, 0, 0})
				return err
			} else if err != nil {
				return err
			}
		}
	}
	sendErr := send()
	// clamd answers even when it cuts the stream short.
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Minute))
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.SetReadDeadline(deadline)
	}
	raw, err := io.ReadAll(io.LimitReader(c, 4<<10))
	reply := strings.TrimRight(string(raw), "\x00\n")
	switch {
	case strings.Contains(reply, "size limit exceeded"):
		r.add("clamav", "too_large", verdictMalicious, reply)
	case strings.HasSuffix(reply, " FOUND"):
		name := strings.TrimSuffix(strings.TrimPrefix(reply, "stream: "), " FOUND")
		// Includes Heuristics.Limits.Exceeded: what clamd would skip is rejected.
		r.add("clamav", name, verdictMalicious, reply)
	case sendErr != nil:
		return sendErr
	case strings.HasSuffix(reply, " OK"):
	default:
		return fmt.Errorf("unexpected reply %q: %v", clean(reply), err)
	}
	return nil
}

// runYara scans a file or directory. Severity comes from the rule's metadata.
func (s scanner) runYara(ctx context.Context, target string, names map[string]string, r *report) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, s.yara, "--no-follow-symlinks", "--print-meta", "--recursive", s.rules, target)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	// yara exits 0 even when it could not read a file.
	if err != nil || strings.Contains(stderr.String(), "error") {
		return fmt.Errorf("%w: %s", errors.Join(err, errors.New("yara failed")), clean(stderr.String()))
	}
	lines := bufio.NewScanner(bytes.NewReader(out))
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		rule, rest, _ := strings.Cut(lines.Text(), " [")
		meta, file, ok := strings.Cut(rest, "] ")
		if !ok {
			return fmt.Errorf("unexpected yara output %q", clean(lines.Text()))
		}
		severity := verdictSuspicious
		if strings.Contains(meta, `severity="`+verdictMalicious+`"`) {
			severity = verdictMalicious
		}
		r.add("yara", rule, severity, names[file])
	}
	return lines.Err()
}

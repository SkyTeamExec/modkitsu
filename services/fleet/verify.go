package main

// Proving that somebody runs a server: a DNS record, or the code in its MOTD.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/mcstatus"
)

const defaultPort = 25565

var hostPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

// normalize writes an address one way: lower case, without the default port.
func normalize(address string) (string, bool) {
	address = strings.ToLower(strings.TrimSpace(address))
	host, port := address, defaultPort
	if h, p, err := net.SplitHostPort(address); err == nil {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return "", false
		}
		host, port = h, n
	}
	host = strings.TrimSuffix(host, ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return "", false
		}
		host = ip.Unmap().String()
	} else if len(host) > 253 || !hostPattern.MatchString(host) {
		return "", false
	}
	if port != defaultPort {
		return net.JoinHostPort(host, strconv.Itoa(port)), true
	}
	return host, true
}

func split(address string) (string, string) {
	if h, p, err := net.SplitHostPort(address); err == nil {
		return h, p
	}
	return address, strconv.Itoa(defaultPort)
}

var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"),
	// IPv6 ranges that carry an IPv4 address, which may be a private one.
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("2002::/16"),
}

// public reports whether ip is safe to connect to on somebody's word.
func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	return !slices.ContainsFunc(reserved, func(p netip.Prefix) bool { return p.Contains(ip) })
}

func (a *api) proven(ctx context.Context, method, address, code string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	host, port := split(address)
	switch method {
	case "dns":
		if _, err := netip.ParseAddr(host); err == nil {
			return false, httpx.Invalid("invalid_method", "an IP address has no DNS record; use the MOTD")
		}
		records, err := a.lookupTXT(ctx, "_modkitsu."+host)
		if e, ok := errors.AsType[*net.DNSError](err); ok && e.IsNotFound {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("look up TXT: %w", err)
		}
		return slices.Contains(records, "modkitsu-verify="+code), nil
	case "motd":
		// ponytail: no SRV lookup; a server behind an SRV record proves itself with DNS or lists host:port.
		motd, err := a.motd(ctx, host, port)
		if err != nil {
			return false, httpx.Conflict("unreachable", "no Minecraft server answered at this address")
		}
		return strings.Contains(motd, code), nil
	}
	return false, httpx.Invalid("invalid_method", `method must be "dns" or "motd"`)
}

// motd asks the server for its status and returns the text of its description.
func (a *api) motd(ctx context.Context, host, port string) (string, error) {
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return "", err
	}
	// The address that was checked is the one that is dialled, so a second lookup
	// cannot swap in a private one.
	i := slices.IndexFunc(ips, a.dialable)
	if i < 0 {
		return "", errors.New("not a public address")
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return "", err
	}
	var d net.Dialer
	c, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(ips[i].Unmap(), uint16(n)).String())
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(deadline)
	}
	raw, err := mcstatus.Ask(c, host, uint16(n))
	if err != nil {
		return "", err
	}
	var status struct {
		Description any `json:"description"`
	}
	if err := json.Unmarshal(raw, &status); err != nil {
		return "", err
	}
	var b strings.Builder
	flatten(&b, status.Description)
	return b.String(), nil
}

// flatten joins the text of a chat component, however it is nested.
func flatten(b *strings.Builder, v any) {
	switch v := v.(type) {
	case string:
		b.WriteString(v)
	case []any:
		for _, e := range v {
			flatten(b, e)
		}
	case map[string]any:
		flatten(b, v["text"])
		flatten(b, v["extra"])
	}
}

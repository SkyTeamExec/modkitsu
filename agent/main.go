// Command modkitsu-agent connects a machine to ModKitsu.
//
//	modkitsu-agent enroll --url https://modkitsu.com --token <token>
//	modkitsu-agent run       the connection, without root
//	modkitsu-agent link      carries players from the relays to the servers, without root
//	modkitsu-agent helper    what needs root, behind a unix socket
//	modkitsu-agent settle    exchanges the agent for a newer one; the helper starts it
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/UnknowUser0/modkitsu/agent/host"
	"github.com/UnknowUser0/modkitsu/agent/link"
	"github.com/UnknowUser0/modkitsu/agent/players"
	"github.com/UnknowUser0/modkitsu/agent/update"
	"github.com/UnknowUser0/modkitsu/platform/machine"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const (
	stateFile  = "/var/lib/modkitsu-agent/state.json"
	socketFile = "/run/modkitsu/helper.sock"
	policyFile = "/etc/modkitsu/policy.json"
	routesFile = "/var/lib/modkitsu-agent/relays.json"
	program    = "/usr/local/bin/modkitsu-agent"
	linkFile   = "/etc/systemd/system/modkitsu-link.service"
	dataDir    = "/var/lib/modkitsu"
	updateDir  = "/var/lib/modkitsu/update"
	group      = "modkitsu-agent"
)

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("exit", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: modkitsu-agent enroll|run|link|helper|settle|version")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	state := flags.String("state", stateFile, "where the keys of this node are kept")
	socket := flags.String("socket", socketFile, "the helper's socket")
	switch args[0] {
	case "enroll":
		address := flags.String("url", "https://modkitsu.com", "ModKitsu")
		token := flags.String("token", "", "the one-time token from the dashboard")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		s, err := link.Enroll(ctx, *address, *token, hello(host.Dial(*socket)))
		if err != nil {
			return err
		}
		return s.Save(*state)
	case "run":
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		return connect(ctx, *state, *socket)
	case "link":
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		return carry(ctx, *state)
	case "link-version":
		fmt.Println(update.LinkVersion)
		return nil
	case "helper":
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		return helper(ctx, *socket)
	case "settle": // a copy of the agent that made way for a newer one
		return update.System(updateDir).Settle(ctx)
	case "version":
		fmt.Println(update.Version)
		return nil
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func connect(ctx context.Context, path, socket string) error {
	node := host.Dial(socket)
	s, err := link.Load(path)
	if err != nil {
		return fmt.Errorf("enroll this node first: %w", err)
	}
	updates := update.Client{URL: s.URL, Web: http.DefaultClient, Helper: host.Socket(socket)}
	greeting := func() nodeproto.Hello {
		h := hello(node)
		h.Updates = updates.Able(ctx)
		return h
	}
	routes := func(r players.Routes) {
		if err := players.Save(routesFile, r); err != nil {
			slog.Error("routes for the relay link", "error", err)
		}
	}
	c := &link.Client{State: s, Logs: node.Logs, Files: node, Routes: routes,
		Connected: func() {
			if err := updates.Confirm(ctx); err != nil {
				slog.Warn("confirm the update", "error", err)
			}
		},
		Hello: greeting,
		Usage: func() nodeproto.Usage {
			u := usage()
			states, err := node.States(ctx)
			if err != nil {
				slog.Warn("server states", "error", err)
			}
			u.Servers = states
			return u
		},
		Handle: func(ctx context.Context, c nodeproto.Command) (any, error) {
			if c.Kind == nodeproto.Diagnose {
				return map[string]any{"hello": greeting(), "usage": usage()}, nil
			}
			if c.Kind == nodeproto.AgentUpdate { // ModKitsu says when; only a signed build is taken
				return nil, updates.Start(ctx)
			}
			return host.Do(ctx, node, c)
		},
	}
	err = c.Run(ctx)
	if errors.Is(err, link.ErrRevoked) {
		// The servers keep running: they are the owner's.
		slog.Info("this node was removed; nothing to connect to")
		routes(players.Routes{})
		return nil
	}
	return err
}

// carry runs until ctx ends, or until a newer version of it is installed and nobody
// plays through it. It does not notice when the agent is replaced.
func carry(ctx context.Context, state string) error {
	s, err := link.Load(state)
	for ; err != nil; s, err = link.Load(state) { // until this machine is enrolled
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	l := &players.Link{Key: s.Sign}
	go l.Follow(ctx, routesFile)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Minute):
		}
		installed, err := exec.CommandContext(ctx, program, "link-version").Output()
		if err == nil && l.MayStepAside(update.LinkVersion, strings.TrimSpace(string(installed))) {
			slog.Info("a newer relay link is installed and nobody plays; restarting into it")
			return nil // systemd starts it again
		}
	}
}

// The unit of the link. The helper writes it, so that a node that updates itself gets it too.
const linkUnit = `[Unit]
Description=ModKitsu link: carries players from the relays, and keeps running while the agent is updated
Wants=network-online.target
After=network-online.target
StartLimitIntervalSec=300
StartLimitBurst=10

[Service]
ExecStart=` + program + ` link
User=` + group + `
Group=` + group + `
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
CapabilityBoundingSet=
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
`

// ensureLink starts the link without ever restarting one that runs: players are on it.
func ensureLink(ctx context.Context) error {
	systemctl := func(args ...string) error {
		out, err := exec.CommandContext(ctx, "systemctl", args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("systemctl %v: %w: %s", args, err, out)
		}
		return nil
	}
	if b, _ := os.ReadFile(linkFile); string(b) != linkUnit {
		if err := os.WriteFile(linkFile, []byte(linkUnit), 0o644); err != nil { //nolint:gosec // units are public
			return err
		}
		if err := systemctl("daemon-reload"); err != nil {
			return err
		}
	}
	_ = systemctl("reset-failed", "modkitsu-link.service") // fails when it never failed
	return systemctl("enable", "--now", "--no-block", "modkitsu-link.service")
}

func helper(ctx context.Context, socket string) error {
	policy, err := host.LoadPolicy(policyFile)
	if err != nil {
		return err
	}
	_ = os.Remove(socket)
	old := umask(0o177) // no moment in which others may connect
	ln, err := net.Listen("unix", socket)
	umask(old)
	if err != nil {
		return err
	}
	g, err := user.LookupGroup(group)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		return err
	}
	if err := os.Chown(socket, -1, gid); err != nil {
		return err
	}
	if err := os.Chmod(socket, 0o660); err != nil {
		return err
	}
	if err := ensureLink(ctx); err != nil {
		slog.Error("the relay link is not running; servers behind the relay take no players", "error", err)
	}
	machine := host.Host{Root: dataDir, Policy: policy}
	go machine.KeepSnapshots(ctx)
	go machine.KeepVoice(ctx)
	mux := http.NewServeMux()
	mux.Handle("/", host.Handler(machine))
	if policy.AutoUpdate {
		updater := update.System(updateDir)
		mux.Handle("/update", updater.Handler())
		mux.Handle("/update/", updater.Handler())
		updater.Resume(ctx)
	}
	s := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { <-ctx.Done(); _ = s.Close() }()
	if err := s.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func hello(node host.Node) nodeproto.Hello {
	return nodeproto.Hello{Version: update.Version, OS: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU(),
		MemoryMB: machine.Memory("MemTotal:"), Runtimes: node.Runtimes()}
}

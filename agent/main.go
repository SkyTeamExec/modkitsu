// Command modkitsu-agent connects a machine to ModKitsu.
//
//	modkitsu-agent enroll --url https://modkitsu.com --token <token>
//	modkitsu-agent run       the connection, without root
//	modkitsu-agent helper    what needs root, behind a unix socket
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
	"os/signal"
	"os/user"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/UnknowUser0/modkitsu/agent/host"
	"github.com/UnknowUser0/modkitsu/agent/link"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

var version = "dev" // set when built

const (
	stateFile  = "/var/lib/modkitsu-agent/state.json"
	socketFile = "/run/modkitsu/helper.sock"
	policyFile = "/etc/modkitsu/policy.json"
	dataDir    = "/var/lib/modkitsu"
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
		return errors.New("usage: modkitsu-agent enroll|run|helper|version")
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
		return connect(ctx, *state, host.Dial(*socket))
	case "helper":
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		return helper(ctx, *socket)
	case "version":
		fmt.Println(version)
		return nil
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func connect(ctx context.Context, path string, node host.Node) error {
	s, err := link.Load(path)
	if err != nil {
		return fmt.Errorf("enroll this node first: %w", err)
	}
	c := &link.Client{State: s, Logs: node.Logs, Files: node,
		Hello: func() nodeproto.Hello { return hello(node) },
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
				return map[string]any{"hello": hello(node), "usage": usage()}, nil
			}
			return host.Do(ctx, node, c)
		},
	}
	err = c.Run(ctx)
	if errors.Is(err, link.ErrRevoked) {
		// The servers keep running: they are the owner's.
		slog.Info("this node was removed; nothing to connect to")
		return nil
	}
	return err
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
	s := &http.Server{Handler: host.Handler(host.Host{Root: dataDir, Policy: policy}), ReadHeaderTimeout: 5 * time.Second}
	go func() { <-ctx.Done(); _ = s.Close() }()
	if err := s.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func hello(node host.Node) nodeproto.Hello {
	return nodeproto.Hello{Version: version, OS: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU(),
		MemoryMB: memory("MemTotal:"), Runtimes: node.Runtimes()}
}

// memory reads one figure of /proc/meminfo, in MB.
func memory(name string) int {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for line := range strings.Lines(string(b)) {
		if f := strings.Fields(line); len(f) > 1 && f[0] == name {
			kb, _ := strconv.Atoi(f[1])
			return kb / 1024
		}
	}
	return 0
}

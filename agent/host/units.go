package host

import (
	"fmt"
	"maps"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

func mapsKeys(m map[string]string) func(func(string) bool) { return maps.Keys(m) }

// heap leaves room beside the heap for what else a Java process needs.
func heap(memoryMB int) int { return memoryMB - max(256, memoryMB/5) }

// java arguments; the agent writes them itself.
func javaArgs(s nodeproto.Server) []string {
	return []string{"-Xms256M", "-Xmx" + strconv.Itoa(heap(s.MemoryMB)) + "M", "-jar", "server.jar", "nogui"}
}

// container is the command of a server in Docker or Podman. The container gets the server's
// directory and its port, and nothing else.
func (h Host) container(s nodeproto.Server, runAs string) []string {
	port := strconv.Itoa(s.Port)
	open := port + ":" + port
	if s.Local {
		open = "127.0.0.1:" + open
	}
	args := []string{"/usr/bin/" + s.Runtime, "run", "--rm", "-i", "--name", unit(s.ID), "--user", runAs,
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only", "--tmpfs", "/tmp",
		"--memory", strconv.Itoa(s.MemoryMB) + "m", "--pids-limit", "1024",
		"-v", h.dir(s.ID) + ":/data", "-w", "/data", "-p", open + "/tcp", "-p", open + "/udp"}
	if s.CPUPercent > 0 {
		args = append(args, "--cpus", strconv.FormatFloat(float64(s.CPUPercent)/100, 'f', 2, 64))
	}
	args = append(args, "docker.io/library/eclipse-temurin:"+strconv.Itoa(s.JavaMajor)+"-jre", "java")
	return append(args, javaArgs(s)...)
}

// quote writes one word of an Exec line. % and $ mean something to systemd.
func quote(word string) string {
	word = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%", "$", "$$").Replace(word)
	return `"` + word + `"`
}

func line(words ...string) string {
	for i, w := range words {
		words[i] = quote(w)
	}
	return strings.Join(words, " ")
}

// units are the socket that holds the console's input open and the service.
func (h Host) units(s nodeproto.Server) (socket, service string) {
	name, dir, pipe := unit(s.ID), h.dir(s.ID), h.pipe(s.ID)
	socket = fmt.Sprintf(`[Unit]
Description=Console of %s

[Socket]
ListenFIFO=%s
SocketMode=0600
RemoveOnStop=yes
`, name, pipe)
	if !h.User && s.Runtime == "native" {
		socket += "SocketUser=" + account(s.ID) + "\n" // ExecStop writes to it as that user
	}

	start := line(append([]string{filepath.Join(h.javaDir(s.JavaMajor), "bin", "java")}, javaArgs(s)...)...)
	var after, clean string
	sandbox := ""
	if s.Runtime != "native" {
		// The user inside is the server's own; $(id) is resolved by the shell below.
		runAs := "65534:65534"
		if !h.User {
			runAs = "@OWNER@"
		}
		start = line(h.container(s, runAs)...)
		if !h.User {
			start = "/bin/sh -c " + quote("exec "+strings.ReplaceAll(shell(h.container(s, runAs)), "'@OWNER@'", `"$(id -u `+account(s.ID)+`):$(id -g `+account(s.ID)+`)"`))
		}
		if s.Runtime == "docker" {
			after = "Requires=docker.service\nAfter=docker.service\n" // Podman has no daemon
		}
		engine := "/usr/bin/" + s.Runtime
		clean = "ExecStartPre=-" + engine + " rm -f " + name + "\nExecStopPost=-" + engine + " rm -f " + name + "\n"
	} else {
		sandbox = fmt.Sprintf("MemoryMax=%dM\nTasksMax=1024\nNoNewPrivileges=yes\n", s.MemoryMB)
		if s.CPUPercent > 0 {
			sandbox += fmt.Sprintf("CPUQuota=%d%%\n", s.CPUPercent)
		}
		if !h.User {
			sandbox += fmt.Sprintf(`User=%s
ProtectSystem=strict
ProtectHome=yes
ProtectProc=invisible
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
PrivateTmp=yes
PrivateDevices=yes
RestrictSUIDSGID=yes
CapabilityBoundingSet=
ReadWritePaths=%s
IPAddressDeny=169.254.169.254
`, account(s.ID), dir)
		}
	}
	restart := "no"
	if s.AutoRestart {
		restart = "on-failure"
	}
	// "stop" on the console saves the world; systemd only insists after a while.
	stop := "/bin/sh -c " + quote("echo stop > '"+pipe+"'; while kill -0 $MAINPID 2>/dev/null; do sleep 0.5; done")
	// $MAINPID is for systemd to fill in.
	stop = strings.ReplaceAll(stop, "$$MAINPID", "$MAINPID")
	wanted := "multi-user.target"
	if h.User {
		wanted = "default.target"
	}
	service = fmt.Sprintf(`[Unit]
Description=Minecraft server %s
Requires=%s.socket
After=%s.socket network-online.target
%sStartLimitIntervalSec=600
StartLimitBurst=5

[Service]
Sockets=%s.socket
StandardInput=socket
StandardOutput=journal
StandardError=journal
WorkingDirectory=%s
%sExecStart=%s
ExecStop=%s
TimeoutStopSec=90
SuccessExitStatus=143
Restart=%s
RestartSec=10
%s
[Install]
WantedBy=%s
`, name, name, name, after, name, dir, clean, start, stop, restart, sandbox, wanted)
	return socket, service
}

// shell writes words for sh, each in single quotes.
func shell(words []string) string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
	}
	return strings.Join(out, " ")
}

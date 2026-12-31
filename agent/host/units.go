package host

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

func mapsKeys(m map[string]string) func(func(string) bool) { return maps.Keys(m) }

// heap leaves room beside the heap for what else a Java process needs. The loaders with an installer
// need more: Forge 1.17.1 took 400 MB beside a full heap, and was killed for it in 2 GB.
func heap(s nodeproto.Server) int {
	beside := max(256, s.MemoryMB/5)
	if s.Setup != nil {
		beside = max(beside, min(640, s.MemoryMB/3))
	}
	return s.MemoryMB - beside
}

// fewArenas keeps the C library from holding hundreds of MB for threads that gave them back.
const fewArenas = "MALLOC_ARENA_MAX=2"

// java arguments; the agent writes them itself.
func (h Host) javaArgs(s nodeproto.Server) []string {
	start := "server.jar"
	if root, err := os.OpenRoot(h.dir(s.ID)); err == nil {
		start = cmp.Or(launcher(root, s.Setup), start)
		_ = root.Close()
	}
	args := []string{"-Xms256M", "-Xmx" + strconv.Itoa(heap(s)) + "M"}
	if !strings.HasPrefix(start, "@") {
		args = append(args, "-jar")
	}
	return append(args, start, "nogui")
}

// container runs Java in Docker or Podman. The container gets the server's directory
// and the ports, and nothing else.
func (h Host) container(s nodeproto.Server, name, runAs string, ports, java []string) []string {
	args := []string{"/usr/bin/" + s.Runtime, "run", "--rm", "-i", "--name", name, "--user", runAs,
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only", "--tmpfs", "/tmp",
		"--memory", strconv.Itoa(s.MemoryMB) + "m", "--pids-limit", "1024", "-e", fewArenas,
		"-v", h.dir(s.ID) + ":/data", "-w", "/data"}
	for _, p := range ports {
		args = append(args, "-p", p)
	}
	if s.CPUPercent > 0 {
		args = append(args, "--cpus", strconv.FormatFloat(float64(s.CPUPercent)/100, 'f', 2, 64))
	}
	kind := "-jre"
	if s.JavaMajor == 16 { // which 1.17 needs, only comes with the compiler
		kind = "-jdk"
	}
	args = append(args, "docker.io/library/eclipse-temurin:"+strconv.Itoa(s.JavaMajor)+kind, "java")
	return append(args, java...)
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

// contained is a shell command: the user inside is the server's own, whose number only
// the machine knows.
func (h Host) contained(s nodeproto.Server, name string, ports, java []string) string {
	if h.User {
		return "exec " + shell(h.container(s, name, "65534:65534", ports, java))
	}
	return "exec " + strings.ReplaceAll(shell(h.container(s, name, "@OWNER@", ports, java)), "'@OWNER@'",
		`"$(id -u `+account(s.ID)+`):$(id -g `+account(s.ID)+`)"`)
}

// sandbox is what holds a native server back, as lines of its unit.
func (h Host) sandbox(s nodeproto.Server) string {
	sandbox := fmt.Sprintf("MemoryMax=%dM\nTasksMax=1024\nNoNewPrivileges=yes\nEnvironment=%s\n", s.MemoryMB, fewArenas)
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
`, account(s.ID), h.dir(s.ID))
	}
	return sandbox
}

// stopScript says "stop" on the console, which saves the world; systemd only insists after a while.
// It also runs after a server ended by itself. Nothing may be left in the pipe then: that would start
// the unit through its socket, only to stop it at once.
func stopScript(pipe string) string {
	return "if kill -0 $MAINPID 2>/dev/null; then echo stop > '" + pipe + "'; fi; while kill -0 $MAINPID 2>/dev/null; do sleep 0.5; done"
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

	start := line(append([]string{filepath.Join(h.javaDir(s.JavaMajor), "bin", "java")}, h.javaArgs(s)...)...)
	var after, clean string
	sandbox := ""
	if s.Runtime != "native" {
		port := strconv.Itoa(s.Port)
		open := port + ":" + port
		if s.Local {
			open = "127.0.0.1:" + open
		}
		start = "/bin/sh -c " + quote(h.contained(s, name, []string{open + "/tcp", open + "/udp"}, h.javaArgs(s)))
		if s.Runtime == "docker" {
			after = "Requires=docker.service\nAfter=docker.service\n" // Podman has no daemon
		}
		engine := "/usr/bin/" + s.Runtime
		clean = "ExecStartPre=-" + engine + " rm -f " + name + "\nExecStopPost=-" + engine + " rm -f " + name + "\n"
	} else {
		sandbox = h.sandbox(s)
	}
	restart := "no"
	if s.AutoRestart {
		restart = "on-failure"
	}
	stop := "/bin/sh -c " + quote(stopScript(pipe))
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

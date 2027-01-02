// Package nodeproto is what fleet and the agent on a node say to each other.
// The agent only ever acts on the command kinds named here: there is no way to
// send it a shell command.
package nodeproto

import (
	"crypto/ed25519"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Message is one WebSocket frame, as JSON. Type says which field is set.
// Message types of a console: watch and unwatch to the node, lines and ended
// from it.
const (
	TypeWatch   = "watch"
	TypeUnwatch = "unwatch"
	TypeLines   = "lines"
	TypeEnded   = "ended"
)

type Message struct {
	Type      string     `json:"type"`
	Nonce     []byte     `json:"nonce,omitempty"`     // challenge
	NodeID    *uuid.UUID `json:"node_id,omitempty"`   // auth
	Signature []byte     `json:"signature,omitempty"` // auth
	Hello     *Hello     `json:"hello,omitempty"`     // auth
	Command   *Command   `json:"command,omitempty"`   // command
	Result    *Result    `json:"result,omitempty"`    // result
	Usage     *Usage     `json:"usage,omitempty"`     // heartbeat
	// Stream names one console being read; Server and Lines go with it.
	Stream *uuid.UUID `json:"stream,omitempty"`
	Server *uuid.UUID `json:"server,omitempty"`
	Lines  []string   `json:"lines,omitempty"`
	// Relayed replaces what the node was told before.
	Relayed *Relayed `json:"relayed,omitempty"` // relays
}

// Message types.
const (
	TypeChallenge = "challenge"
	TypeAuth      = "auth"
	TypeWelcome   = "welcome"
	TypeHeartbeat = "heartbeat"
	TypeCommand   = "command"
	TypeResult    = "result"
)

// Command kinds.
const (
	Diagnose      = "diagnose"
	AgentUpdate   = "agent.update"   // the node looks for a newer signed agent
	ServerApply   = "server.apply"   // payload: Apply
	ServerPower   = "server.power"   // payload: Power
	ServerDelete  = "server.delete"  // payload: Power without an action
	ServerConsole = "server.console" // payload: Console
	Files         = "files"          // payload: FileOp
	FileSend      = "file.send"      // payload: Transfer; the node uploads the file
	FileReceive   = "file.receive"   // payload: Transfer; the node downloads it
	Snapshots     = "snapshots"      // payload: SnapshotOp; the answer to "list" is SnapshotList
	SnapshotSend  = "snapshot.send"  // payload: Transfer, with the snapshot's name as its path
)

// RevokedStatus is the close code of a node that was removed: stop trying.
const RevokedStatus = 4001

// Hello describes the node.
type Hello struct {
	Version  string   `json:"version"`
	OS       string   `json:"os"`
	Arch     string   `json:"arch"`
	CPUs     int      `json:"cpus"`
	MemoryMB int      `json:"memory_mb"`
	Runtimes []string `json:"runtimes"` // "native", "podman", "docker"
	// Updates tells that it replaces itself by newer versions.
	Updates bool `json:"updates,omitempty"`
}

// Usage is what the node uses right now.
type Usage struct {
	CPUPercent   float64 `json:"cpu_percent"`
	MemoryUsedMB int     `json:"memory_used_mb"`
	DiskFreeMB   int     `json:"disk_free_mb"`
	DiskTotalMB  int     `json:"disk_total_mb"`
	// Per second, over all networks but the loopback.
	ReceivedBytes int64 `json:"received_bytes"`
	SentBytes     int64 `json:"sent_bytes"`
	// The same networks since the machine started.
	ReceivedTotal int64 `json:"received_total"`
	SentTotal     int64 `json:"sent_total"`
	// Per second, over all disks.
	ReadBytes    int64 `json:"read_bytes"`
	WrittenBytes int64 `json:"written_bytes"`
	// Servers is what each server on the node is doing.
	Servers []ServerState `json:"servers,omitempty"`
}

// Server states.
const (
	Stopped  = "stopped"
	Starting = "starting"
	Running  = "running"
	Stopping = "stopping"
	Crashed  = "crashed"
)

// ServerState is how one server is.
type ServerState struct {
	ID       uuid.UUID `json:"id"`
	Status   string    `json:"status"`
	Port     int       `json:"port"`
	MemoryMB int       `json:"memory_mb"`
	// CPUPercent is 100 for one core.
	CPUPercent float64 `json:"cpu_percent"`
	// DiskMB is the size of its folder, measured now and then; 0 until it is known.
	DiskMB int `json:"disk_mb"`
	// Traffic is what it received and sent since it started; nil if that is not known.
	Traffic *Traffic `json:"traffic,omitempty"`
	// Reason is why it crashed, CrashMemory or CrashError, or DiskFull while it may not run for that; else empty.
	Reason string `json:"reason,omitempty"`
	// Since is when it was started; nil while it does not run.
	Since *time.Time `json:"since,omitempty"`
	// Players is what it tells everybody who asks; nil until it answers.
	Players *Players `json:"players,omitempty"`
	// OnlineMode is whether only accounts of Microsoft may join.
	OnlineMode bool `json:"online_mode"`
}

// MostNames is how many players of a server are named.
const MostNames = 200

// Players are those in a server. Names may be fewer: a server need not tell them.
type Players struct {
	Online int      `json:"online"`
	Most   int      `json:"most"`
	Names  []string `json:"names,omitempty"`
}

// Traffic counts bytes.
type Traffic struct {
	Received int64 `json:"received"`
	Sent     int64 `json:"sent"`
}

// Why a server crashed.
const (
	CrashMemory = "memory"
	CrashError  = "error"
	DiskFull    = "disk"
)

// Download is a file a node fetches itself, checked against the hash if any.
type Download struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256,omitempty"`
	SHA1   string `json:"sha1,omitempty"`
	SHA512 string `json:"sha512,omitempty"`
}

// Server is everything a node needs to run one Minecraft server. It holds no
// command line: the agent builds that itself.
type Server struct {
	ID          uuid.UUID         `json:"id"`
	Runtime     string            `json:"runtime"` // "native", "podman" or "docker"
	MemoryMB    int               `json:"memory_mb"`
	CPUPercent  int               `json:"cpu_percent"`       // 100 is one core; 0 is no limit
	DiskMB      int               `json:"disk_mb,omitempty"` // the most its folder may hold; 0 is no limit
	Port        int               `json:"port"`
	JavaMajor   int               `json:"java_major"`
	Java        Download          `json:"java"` // a tar.gz of a JRE, for the native runtime
	Jar         Download          `json:"jar"`
	Properties  map[string]string `json:"properties,omitempty"`
	EULA        bool              `json:"eula"` // the owner accepted the Minecraft EULA
	AutoRestart bool              `json:"auto_restart"`
	// Local opens the port to this machine only: players come through a relay.
	Local bool `json:"local,omitempty"`
	// Setup is set for software that Jar installs and is not itself.
	Setup *Setup `json:"setup,omitempty"`
	// Software is what people call it, such as "Paper 1.21.4".
	Software  string        `json:"software,omitempty"`
	Snapshots *SnapshotRule `json:"snapshots,omitempty"`
}

// Setup says which installer Jar is, and for what. The agent knows how to run each.
type Setup struct {
	Kind   string `json:"kind"`   // "forge", "neoforge" or "quilt"
	Game   string `json:"game"`   // version of Minecraft
	Loader string `json:"loader"` // version of the loader
}

// SnapshotRule is when a node makes snapshots of a server by itself.
type SnapshotRule struct {
	EveryHours int       `json:"every_hours"` // 0: never
	From       time.Time `json:"from"`        // the first one; the others follow from it
	Keep       int       `json:"keep"`        // how many of these; those made by hand stay
	WorldsOnly bool      `json:"worlds_only"`
}

// SnapshotOp is one thing to do with the snapshots of a server. Op is "list",
// "make", "restore" or "delete". Making and restoring go on after the answer.
type SnapshotOp struct {
	ID         uuid.UUID `json:"id"`
	Op         string    `json:"op"`
	Name       string    `json:"name,omitempty"`
	WorldsOnly bool      `json:"worlds_only,omitempty"`
}

// Snapshot is a copy of a server that is kept on its node.
type Snapshot struct {
	Name       string    `json:"name"`
	At         time.Time `json:"at"`
	Size       int64     `json:"size"`
	Auto       bool      `json:"auto"`
	WorldsOnly bool      `json:"worlds_only"`
	Software   string    `json:"software"`
}

// SnapshotList is what a node has of one server.
type SnapshotList struct {
	Items  []Snapshot `json:"items"`  // newest first
	Doing  string     `json:"doing"`  // "make", "restore" or empty
	Failed string     `json:"failed"` // why the last one did not work, until one does
	Free   int64      `json:"free"`   // bytes left on that disk
	Folder string     `json:"folder"`
}

// Apply installs or changes a server. Reinstall replaces the server software
// and leaves the world.
type Apply struct {
	Server    Server `json:"server"`
	Reinstall bool   `json:"reinstall,omitempty"`
}

// Console is one line typed into a server.
type Console struct {
	ID   uuid.UUID `json:"id"`
	Line string    `json:"line"`
}

// FileOp is one operation of the file manager. Paths are relative to the server's
// folder. Op is "list", "mkdir", "rename", "copy", "delete", "zip", "unzip", or one of two that
// only fleet asks for: "fetch", a mod or plugin that the node downloads itself, and "sums", which
// answers with a FileSum for each file of a folder, and "share", which zips what players need.
type FileOp struct {
	ID    uuid.UUID `json:"id"`
	Op    string    `json:"op"`
	Path  string    `json:"path,omitempty"`
	To    string    `json:"to,omitempty"`
	Paths []string  `json:"paths,omitempty"`
	From  *Download `json:"from,omitempty"`
}

// FileEntry is one line of a folder.
type FileEntry struct {
	Name     string    `json:"name"`
	Dir      bool      `json:"dir"`
	Link     bool      `json:"link,omitempty"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// Shared is the answer to "share".
type Shared struct {
	Files int `json:"files"`
	// KeptBack looked like they hold a secret, or were too large.
	KeptBack []string `json:"kept_back"`
}

// FileSum is what a file is recognised by.
type FileSum struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA512 string `json:"sha512"`
	// Fingerprint is how CurseForge names it: MurmurHash2 of all but white space.
	Fingerprint uint32 `json:"fingerprint"`
}

// Transfer moves one file through ModKitsu without it being stored there.
type Transfer struct {
	ID    uuid.UUID `json:"id"` // of the server
	Path  string    `json:"path"`
	Token string    `json:"token"` // one use, for /v1/agent/transfers/{token}
}

// Power starts or ends a server.
type Power struct {
	ID     uuid.UUID `json:"id"`
	Action string    `json:"action,omitempty"` // "start", "stop", "restart", "kill"
}

// Command asks the node to do one thing. The same ID is done once.
type Command struct {
	ID uuid.UUID `json:"id"`
	// Server is set for commands of one server: the node does those in order.
	Server   *uuid.UUID      `json:"server,omitempty"`
	Kind     string          `json:"kind"`
	Deadline time.Time       `json:"deadline"`
	Payload  json.RawMessage `json:"payload,omitempty"`
}

// Result is the answer to a command.
type Result struct {
	ID    uuid.UUID       `json:"id"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

func proof(node uuid.UUID, nonce []byte) []byte {
	return append([]byte("modkitsu-agent-v1\n"+node.String()+"\n"), nonce...)
}

// Sign proves to fleet that the sender holds the key of node.
func Sign(key ed25519.PrivateKey, node uuid.UUID, nonce []byte) []byte {
	return ed25519.Sign(key, proof(node, nonce))
}

// Verify checks what Sign made.
func Verify(key ed25519.PublicKey, node uuid.UUID, nonce, signature []byte) bool {
	return len(key) == ed25519.PublicKeySize && ed25519.Verify(key, proof(node, nonce), signature)
}

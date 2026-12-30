package nodeproto

// Relays carry players to servers that no port was opened for. A relay knows
// only what fleet tells it: which node a key is, and what a ticket is good for.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"

	"github.com/google/uuid"
)

// TypeRelays tells a node where to connect, and which servers to hand to players.
const TypeRelays = "relays"

// Relay is one a node connects to or a launcher joins through.
type Relay struct {
	ID      uuid.UUID `json:"id"`
	Address string    `json:"address"` // host:port, UDP for nodes and TCP for launchers
	Pin     string    `json:"pin"`     // SHA-256 of its certificate, in hex
}

// Relayed is what a node hands to the relays. It names no ports: the node knows
// those itself, so nobody can point a relay at something else on the machine.
type Relayed struct {
	Relays  []Relay     `json:"relays"`
	Servers []uuid.UUID `json:"servers"`
}

// Pin is how a relay's certificate is recognised.
func Pin(certificate []byte) string {
	sum := sha256.Sum256(certificate)
	return hex.EncodeToString(sum[:])
}

// Message types between relay and fleet. challenge, auth, welcome and heartbeat are
// as for a node.
const (
	TypeNode   = "node"   // relay asks: which node has this key?
	TypeGone   = "gone"   // relay says: this node left
	TypeRedeem = "redeem" // relay asks: what is this ticket good for?
	TypeAnswer = "answer" // fleet answers node and redeem
	TypeLeft   = "left"   // relay says: this player left
	TypeDrop   = "drop"   // fleet says: end these
)

// RelayMessage is one WebSocket frame between a relay and fleet.
type RelayMessage struct {
	Type      string     `json:"type"`
	Nonce     []byte     `json:"nonce,omitempty"`
	RelayID   *uuid.UUID `json:"relay_id,omitempty"`
	Signature []byte     `json:"signature,omitempty"`
	Version   string     `json:"version,omitempty"`

	Ask    uint64     `json:"ask,omitempty"` // pairs a question with its answer
	Key    []byte     `json:"key,omitempty"`
	Ticket string     `json:"ticket,omitempty"`
	Login  bool       `json:"login,omitempty"` // the player joins, rather than looks at the list
	Node   *uuid.UUID `json:"node,omitempty"`
	Server *uuid.UUID `json:"server,omitempty"`
	Slot   *uuid.UUID `json:"slot,omitempty"`
	Error  string     `json:"error,omitempty"` // for the player to read

	// What the relay holds, said when it signs in: fleet may have forgotten.
	Nodes []uuid.UUID `json:"nodes,omitempty"`
	Slots []Slot      `json:"slots,omitempty"` // also what to drop
}

// Slot is one player who is in a server through a relay.
type Slot struct {
	ID     uuid.UUID `json:"id"`
	Server uuid.UUID `json:"server"`
	User   uuid.UUID `json:"user"`
}

func relayProof(relay uuid.UUID, nonce []byte) []byte {
	return append([]byte("modkitsu-relay-v1\n"+relay.String()+"\n"), nonce...)
}

// SignRelay proves to fleet that the sender holds the key of relay.
func SignRelay(key ed25519.PrivateKey, relay uuid.UUID, nonce []byte) []byte {
	return ed25519.Sign(key, relayProof(relay, nonce))
}

// VerifyRelay checks what SignRelay made.
func VerifyRelay(key ed25519.PublicKey, relay uuid.UUID, nonce, signature []byte) bool {
	return len(key) == ed25519.PublicKeySize && ed25519.Verify(key, relayProof(relay, nonce), signature)
}

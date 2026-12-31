package tunnel

// Voice chat mods speak UDP, beside the connection of the game. The launcher takes their
// packets on the player's computer and sends them over a way of their own, each with its
// length (uint16, big endian) in front; the node speaks UDP with the server again.
// launcher/core/src/relay.rs is the other end.
//
// ponytail: a stream, so a lost packet holds up the ones behind it for a moment; use QUIC
// datagrams as far as the relay, and up to the launcher once it speaks QUIC, if that is heard.

import (
	"encoding/binary"
	"io"
	"net"
	"time"

	"github.com/google/uuid"
)

// Voice is what a Call names in place of a session when packets of a voice chat follow.
var Voice = uuid.Max

// Packets carries packets between a way and a server until either ends, or the server
// was silent for so long: it talks to those who are in the game at least every few
// seconds, so whoever left or was thrown out loses this way too.
func Packets(way End, server net.Conn, silent time.Duration) {
	defer func() { _ = way.Close(); _ = server.Close() }()
	_ = way.SetDeadline(time.Now().Add(silent))
	go func() {
		defer func() { _ = way.Close(); _ = server.Close() }()
		b := make([]byte, 2+1<<16)
		for {
			n, err := server.Read(b[2:])
			if err != nil {
				return
			}
			_ = way.SetDeadline(time.Now().Add(silent))
			binary.BigEndian.PutUint16(b, uint16(n)) //nolint:gosec // UDP carries less
			if _, err := way.Write(b[:2+n]); err != nil {
				return
			}
		}
	}()
	b := make([]byte, 1<<16)
	for {
		if _, err := io.ReadFull(way, b[:2]); err != nil {
			return
		}
		n := binary.BigEndian.Uint16(b)
		if _, err := io.ReadFull(way, b[:n]); err != nil {
			return
		}
		_, _ = server.Write(b[:n]) // a server that is not there is noticed where it is read
	}
}

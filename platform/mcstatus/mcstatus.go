// Package mcstatus asks a Minecraft server what its entry in the multiplayer list says.
package mcstatus

import (
	"encoding/binary"
	"errors"
	"io"
)

const most = 256 << 10 // a status with a large favicon stays well below this

// Ask returns the JSON a server answers with. The caller sets a deadline on c.
func Ask(c io.ReadWriter, host string, port uint16) ([]byte, error) {
	handshake := binary.AppendUvarint(nil, uint64(0xffffffff)) // protocol -1: just asking
	handshake = binary.AppendUvarint(handshake, uint64(len(host)))
	handshake = append(handshake, host...)
	handshake = binary.BigEndian.AppendUint16(handshake, port)
	handshake = binary.AppendUvarint(handshake, 1) // next state: status
	if _, err := c.Write(append(packet(0, handshake), packet(0, nil)...)); err != nil {
		return nil, err
	}
	body, err := readPacket(c)
	if err != nil {
		return nil, err
	}
	id, used := binary.Uvarint(body)
	if used <= 0 || id != 0 {
		return nil, errors.New("not a status response")
	}
	length, more := binary.Uvarint(body[used:])
	if more <= 0 || length != uint64(len(body)-used-more) {
		return nil, errors.New("not a status response")
	}
	return body[used+more:], nil
}

// Answer plays the server for one Ask, for tests of what reads it.
func Answer(c io.ReadWriter, status []byte) error {
	for range 2 { // the handshake and the question
		if _, err := readPacket(c); err != nil {
			return err
		}
	}
	_, err := c.Write(packet(0, append(binary.AppendUvarint(nil, uint64(len(status))), status...)))
	return err
}

func packet(id uint64, body []byte) []byte {
	data := append(binary.AppendUvarint(nil, id), body...)
	return append(binary.AppendUvarint(nil, uint64(len(data))), data...)
}

// oneByte reads the length of a packet without taking any of what follows it.
type oneByte struct{ io.Reader }

func (r oneByte) ReadByte() (byte, error) {
	var b [1]byte
	_, err := io.ReadFull(r.Reader, b[:])
	return b[0], err
}

func readPacket(r io.Reader) ([]byte, error) {
	n, err := binary.ReadUvarint(oneByte{r})
	if err != nil {
		return nil, err
	}
	if n == 0 || n > most {
		return nil, errors.New("packet of a size no status has")
	}
	b := make([]byte, n)
	_, err = io.ReadFull(r, b)
	return b, err
}

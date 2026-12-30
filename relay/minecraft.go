package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
)

var errNotMinecraft = errors.New("not the Minecraft protocol")

// handshake reads the first packet of a Minecraft client and says whether it wants to
// join rather than look. packet is what was read, for the server to get too.
func handshake(in *bufio.Reader) (packet []byte, login bool, err error) {
	size, err := binary.ReadUvarint(in)
	if err != nil || size < 5 || size > 2048 { // mod loaders write into the address
		return nil, false, errNotMinecraft
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(in, body); err != nil {
		return nil, false, err
	}
	// Id 0, protocol version, address, port, and what comes next in one byte.
	if body[0] != 0 {
		return nil, false, errNotMinecraft
	}
	packet = append(binary.AppendUvarint(nil, size), body...)
	switch body[size-1] {
	case 1:
		return packet, false, nil
	case 2, 3: // 3: sent on from another server
		return packet, true, nil
	}
	return nil, false, errNotMinecraft
}

// disconnect is the packet that ends a login with words for the player.
func disconnect(why string) []byte {
	text, _ := json.Marshal(map[string]string{"text": why})
	body := append(binary.AppendUvarint([]byte{0}, uint64(len(text))), text...)
	return append(binary.AppendUvarint(nil, uint64(len(body))), body...)
}

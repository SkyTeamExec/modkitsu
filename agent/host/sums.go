package host

import (
	"crypto/sha512"
	"encoding/hex"
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

type summed struct {
	size     int64
	modified time.Time
	sum      nodeproto.FileSum
}

var sumsSeen sync.Map // path on this machine -> summed

// sums reads the jars in a folder, each only once until it changes.
func (h Host) sums(root *os.Root, name string) ([]nodeproto.FileSum, error) {
	entries, err := list(root, name)
	if err != nil {
		return nil, err
	}
	out := []nodeproto.FileSum{}
	for _, e := range entries {
		if e.Dir || e.Link || !strings.HasSuffix(e.Name, ".jar") {
			continue
		}
		key := path.Join(root.Name(), name, e.Name)
		if v, ok := sumsSeen.Load(key); ok {
			if s := v.(summed); s.size == e.Size && s.modified.Equal(e.Modified) {
				out = append(out, s.sum)
				continue
			}
		}
		sum, err := sumOf(root, path.Join(name, e.Name))
		if err != nil {
			return nil, err
		}
		sum.Name = e.Name
		sumsSeen.Store(key, summed{e.Size, e.Modified, sum})
		out = append(out, sum)
	}
	return out, nil
}

func sumOf(root *os.Root, name string) (out nodeproto.FileSum, err error) {
	f, err := root.Open(name)
	if err != nil {
		return out, err
	}
	defer func() { _ = f.Close() }()
	sha := sha512.New()
	// The fingerprint starts with the length, so the file is read twice rather than held in memory.
	length := uint32(0)
	size, err := io.Copy(io.MultiWriter(sha, solid(func(byte) { length++ })), f)
	if err != nil {
		return out, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return out, err
	}
	m := murmur{h: 1 ^ length}
	if _, err := io.Copy(solid(m.add), f); err != nil {
		return out, err
	}
	return nodeproto.FileSum{Size: size, SHA512: hex.EncodeToString(sha.Sum(nil)), Fingerprint: m.sum()}, nil
}

// solid passes on the bytes that are not white space, as CurseForge counts them.
type solid func(byte)

func (s solid) Write(b []byte) (int, error) {
	for _, c := range b {
		if c != 9 && c != 10 && c != 13 && c != 32 {
			s(c)
		}
	}
	return len(b), nil
}

// murmur is MurmurHash2 of 32 bits, byte by byte.
type murmur struct {
	h, k uint32
	n    uint
}

const murmurMul = 0x5bd1e995

func (m *murmur) add(c byte) {
	m.k |= uint32(c) << (8 * m.n)
	if m.n++; m.n < 4 {
		return
	}
	k := m.k * murmurMul
	k ^= k >> 24
	m.h = m.h*murmurMul ^ k*murmurMul
	m.k, m.n = 0, 0
}

func (m *murmur) sum() uint32 {
	h := m.h
	if m.n > 0 {
		h = (h ^ m.k) * murmurMul
	}
	h ^= h >> 13
	h *= murmurMul
	return h ^ h>>15
}

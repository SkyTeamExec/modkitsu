package tunnel

// A session is one player's connection that outlives the way it takes. The launcher
// and the node are its ends; relays only carry the frames. When a way breaks, the
// launcher comes back on another one, both ends say how much they have, and the rest
// is sent again. launcher/core/src/relay.rs is the other implementation.
//
// On a new way the launcher speaks first: what it has received and the oldest byte it
// can still send, as two uint64. The node answers with one byte, Welcome or Gone, and
// what it has received. Frames follow in both directions: a kind, a length (uint32),
// and that many bytes. Numbers are big endian. The end of a direction counts as one
// more byte, so that it can be acknowledged too.

import (
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"time"
)

// Answers of a node to a launcher that comes with a session.
const (
	Welcome byte = 0
	Gone    byte = 1
)

const (
	frameData byte = 0
	frameAck  byte = 1 // uint64: everything received so far
	frameEnd  byte = 2 // nothing follows in this direction

	largest   = 32 << 10
	unproven  = 4 << 20   // bytes kept for sending again, for each player
	ackAfter  = 256 << 10 // bytes
	ackEvery  = time.Second
	deaf      = 5 * time.Second // a way that is silent this long is broken
	endingFor = linger
)

// ErrGone says that the other end cannot go on with the session.
var ErrGone = errors.New("the session is gone")

// Session is one end. Run it over one way after another until it says it is done.
type Session struct {
	local End
	ways  sync.Mutex // held while a way is in use

	mu       sync.Mutex
	out      []byte // from local, not known to have arrived
	base     uint64 // position of out[0]
	outEnded bool
	outDone  bool   // the end arrived as well
	in       uint64 // received, and written to local
	inEnded  bool
	way      End // in use
	closed   bool
	room     *sync.Cond // out got shorter, or closed
	news     chan struct{}
}

// NewSession carries local, and closes it in the end.
func NewSession(local End) *Session {
	s := &Session{local: local, news: make(chan struct{}, 1)}
	s.room = sync.NewCond(&s.mu)
	go s.listen()
	return s
}

func (s *Session) wake() {
	select {
	case s.news <- struct{}{}:
	default:
	}
}

// listen takes what local says, as long as there is room to keep it.
func (s *Session) listen() {
	buf := make([]byte, largest)
	for {
		s.mu.Lock()
		for len(s.out) >= unproven && !s.closed {
			s.room.Wait()
		}
		closed := s.closed
		s.mu.Unlock()
		if closed {
			return
		}
		n, err := s.local.Read(buf)
		s.mu.Lock()
		s.out = append(s.out, buf[:n]...)
		s.outEnded = s.outEnded || err != nil
		s.mu.Unlock()
		s.wake()
		if err != nil {
			s.soon()
			return
		}
	}
}

// soon ends everything when one direction has ended and the other does not follow.
func (s *Session) soon() { time.AfterFunc(endingFor, s.Close) }

// Close ends the session without telling the other end.
func (s *Session) Close() {
	s.mu.Lock()
	s.closed = true
	way := s.way
	s.mu.Unlock()
	s.room.Broadcast()
	s.wake()
	_ = s.local.Close()
	if way != nil {
		_ = way.Close()
	}
}

// Done says that nothing is left to do: all is said and acknowledged, or it was closed.
func (s *Session) Done() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.done()
}

func (s *Session) done() bool { return s.closed || s.outDone && s.inEnded }

// said is the position after everything that local said, with its end.
func (s *Session) said() uint64 {
	all := s.base + uint64(len(s.out))
	if s.outEnded && !s.outDone {
		all++
	}
	return all
}

// arrived drops what the other end has.
func (s *Session) arrived(have uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if have > s.said() {
		return errors.New("acknowledged more than was said")
	}
	if have <= s.base { // a late one
		return nil
	}
	if n := have - s.base; n > uint64(len(s.out)) {
		s.out, s.outDone = nil, true
	} else {
		s.out = append(make([]byte, 0, len(s.out)-int(n)), s.out[n:]...)
	}
	s.base = have
	s.room.Broadcast()
	return nil
}

// take makes way the one in use, once the one before it has let go.
func (s *Session) take(way End) (free func()) {
	s.mu.Lock()
	old := s.way
	s.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	s.ways.Lock()
	s.mu.Lock()
	s.way = way
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.way = nil
		s.mu.Unlock()
		_ = way.Close()
		s.ways.Unlock()
	}
}

// Greeting is what a launcher says first on a way.
type Greeting struct{ Received, Oldest uint64 }

// Fresh says whether a node that does not know the session can still begin it.
func (g Greeting) Fresh() bool { return g == Greeting{} }

// ReadGreeting is for the node.
func ReadGreeting(way io.Reader) (g Greeting, err error) {
	return g, binary.Read(way, binary.BigEndian, &g)
}

// Refuse tells a launcher that its session is not here any more.
func Refuse(way io.Writer) error {
	_, err := way.Write(append([]byte{Gone}, make([]byte, 8)...))
	return err
}

// Answer goes on with the session on a way where the launcher said g. It returns when
// the way is of no more use.
func (s *Session) Answer(way End, g Greeting) error {
	defer s.take(way)()
	s.mu.Lock()
	in, lost := s.in, g.Received < s.base
	s.mu.Unlock()
	if lost {
		_ = Refuse(way)
		return ErrGone
	}
	if _, err := way.Write(binary.BigEndian.AppendUint64([]byte{Welcome}, in)); err != nil {
		return err
	}
	return s.run(way, g.Received)
}

// Ask is what a launcher does on a way: see Answer.
func (s *Session) Ask(way End) error {
	defer s.take(way)()
	s.mu.Lock()
	g := Greeting{s.in, s.base}
	s.mu.Unlock()
	_ = way.SetDeadline(time.Now().Add(deaf))
	if err := binary.Write(way, binary.BigEndian, g); err != nil {
		return err
	}
	var answer struct {
		Status   byte
		Received uint64
	}
	if err := binary.Read(way, binary.BigEndian, &answer); err != nil {
		return err
	}
	if answer.Status != Welcome || answer.Received < g.Oldest {
		return ErrGone
	}
	return s.run(way, answer.Received)
}

func (s *Session) run(way End, theirs uint64) error {
	if err := s.arrived(theirs); err != nil {
		return err
	}
	heard := make(chan error, 1)
	stop := make(chan struct{})
	go func() {
		heard <- s.hear(way)
		close(stop)
		s.wake()
	}()
	err := s.say(way, theirs, stop)
	_ = way.CloseWrite()
	if err != nil {
		_ = way.Close()
	}
	return errors.Join(err, <-heard)
}

// say sends what local said from position at on, and what was received.
func (s *Session) say(way End, at uint64, stop <-chan struct{}) error {
	tick := time.NewTicker(ackEvery)
	defer tick.Stop()
	var told uint64
	due := true
	for {
		s.mu.Lock()
		at = max(at, s.base)
		var data []byte
		if from := at - s.base; from < uint64(len(s.out)) {
			data = append(data, s.out[from:min(from+largest, uint64(len(s.out)))]...)
		}
		end := data == nil && s.outEnded && at < s.said()
		in, closed, done := s.in, s.closed, s.done()
		due = due || in-told >= ackAfter || done || s.inEnded && in != told
		s.mu.Unlock()
		if closed {
			return ErrGone
		}
		if due {
			if err := frame(way, frameAck, binary.BigEndian.AppendUint64(nil, in)); err != nil {
				return err
			}
			told, due = in, false
		}
		if done {
			return nil
		}
		switch {
		case data != nil:
			if err := frame(way, frameData, data); err != nil {
				return err
			}
			at += uint64(len(data))
			continue
		case end:
			if err := frame(way, frameEnd, nil); err != nil {
				return err
			}
			at++
		}
		select {
		case <-s.news:
		case <-tick.C:
			due = true
		case <-stop:
			if s.Done() {
				continue // the last acknowledgement
			}
			return nil // hear knows why
		}
	}
}

func frame(way io.Writer, kind byte, data []byte) error {
	_, err := way.Write(append(binary.BigEndian.AppendUint32([]byte{kind}, uint32(len(data))), data...))
	return err
}

// hear takes the frames of the other end.
func (s *Session) hear(way End) error {
	buf := make([]byte, largest)
	head := make([]byte, 5)
	for {
		// Set for each read: while local is slow to take what came, nobody is deaf.
		_ = way.SetDeadline(time.Now().Add(deaf))
		if _, err := io.ReadFull(way, head); err != nil {
			if s.Done() {
				return nil
			}
			return err
		}
		size := binary.BigEndian.Uint32(head[1:])
		if size > largest {
			return errors.New("too large a frame")
		}
		if _, err := io.ReadFull(way, buf[:size]); err != nil {
			return err
		}
		_ = way.SetDeadline(time.Time{})
		s.mu.Lock()
		ended := s.inEnded
		s.mu.Unlock()
		switch {
		case head[0] == frameAck && size == 8:
			if err := s.arrived(binary.BigEndian.Uint64(buf)); err != nil {
				return err
			}
		case head[0] == frameData && !ended:
			// A local that has gone takes nothing more; what it said last still counts.
			_, _ = s.local.Write(buf[:size])
			s.mu.Lock()
			s.in += uint64(size)
			s.mu.Unlock()
		case head[0] == frameEnd && size == 0 && !ended:
			_ = s.local.CloseWrite()
			s.mu.Lock()
			s.in++
			s.inEnded = true
			s.mu.Unlock()
			s.soon()
		default:
			return errors.New("not a frame of a session")
		}
		s.wake()
	}
}

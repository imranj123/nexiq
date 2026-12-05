package devicegw

import (
	"errors"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/nexiq/signage/protocol/devicewire"
)

// sendQueue is how many messages may wait for one device. A device that
// falls this far behind is not reading its socket, and is disconnected.
const sendQueue = 64

var (
	errSessionClosed = errors.New("devicegw: socket closed")
	errSlowConsumer  = errors.New("devicegw: device is not reading its socket")
)

// wireConn is the write side of a websocket connection.
type wireConn interface {
	SetWriteDeadline(time.Time) error
	WriteMessage(messageType int, data []byte) error
	WriteControl(messageType int, data []byte, deadline time.Time) error
	Close() error
}

type outgoing struct {
	data    []byte
	expires time.Time
	done    chan error // nil when nobody waits
}

// session is one device socket. A single writer goroutine owns writes, as
// gorilla/websocket requires; everything else queues frames for it.
type session struct {
	id       string
	deviceID string
	epoch    int64
	bootID   string
	conn     wireConn

	out    chan outgoing
	closed chan struct{}
	mu     sync.Mutex // guards isClosed against enqueue, so no frame is stranded
	isOpen bool
	once   sync.Once
}

func newSession(id, deviceID string, epoch int64, bootID string, conn wireConn) *session {
	return &session{
		id: id, deviceID: deviceID, epoch: epoch, bootID: bootID, conn: conn,
		out: make(chan outgoing, sendQueue), closed: make(chan struct{}), isOpen: true,
	}
}

// enqueue hands a frame to the writer without blocking.
func (s *session) enqueue(o outgoing) error {
	s.mu.Lock()
	if !s.isOpen {
		s.mu.Unlock()
		return errSessionClosed
	}
	select {
	case s.out <- o:
		s.mu.Unlock()
		return nil
	default:
		s.mu.Unlock()
		s.shutdown(websocket.CloseTryAgainLater, "too slow")
		return errSlowConsumer
	}
}

// write queues a frame and waits until it is on the wire.
func (s *session) write(data []byte) error {
	return s.writeUntil(data, time.Time{})
}

func (s *session) writeUntil(data []byte, expires time.Time) error {
	done := make(chan error, 1)
	if err := s.enqueue(outgoing{data: data, done: done, expires: expires}); err != nil {
		return err
	}
	// The writer answers every frame it takes, and shutdown answers every
	// frame still queued, so done is always signalled.
	return <-done
}

// writer runs until the session closes, writing queued frames and pings.
func (s *session) writer() {
	ping := time.NewTicker(devicewire.PingEvery)
	defer ping.Stop()
	for {
		select {
		case o := <-s.out:
			if !o.expires.IsZero() && !time.Now().Before(o.expires) {
				if o.done != nil {
					o.done <- errors.New("live input expired")
				}
				continue
			}
			deadline := time.Now().Add(writeWait)
			if !o.expires.IsZero() && o.expires.Before(deadline) {
				deadline = o.expires
			}
			err := s.conn.SetWriteDeadline(deadline)
			if err == nil {
				err = s.conn.WriteMessage(websocket.TextMessage, o.data)
			}
			if o.done != nil {
				o.done <- err
			}
			if err != nil {
				s.shutdown(0, "")
			}
		case <-ping.C:
			if err := s.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait)); err != nil {
				s.shutdown(0, "")
			}
		case <-s.closed:
			for {
				select {
				case o := <-s.out:
					if o.done != nil {
						o.done <- errSessionClosed
					}
				default:
					return
				}
			}
		}
	}
}

// shutdown closes the socket, with a close frame when code is non-zero.
// WriteControl and Close may run concurrently with the reader and the writer.
func (s *session) shutdown(code int, reason string) {
	s.once.Do(func() {
		s.mu.Lock()
		s.isOpen = false
		close(s.closed)
		s.mu.Unlock()
		if code != 0 {
			_ = s.conn.WriteControl(websocket.CloseMessage,
				websocket.FormatCloseMessage(code, reason), time.Now().Add(writeWait))
		}
		_ = s.conn.Close()
	})
}

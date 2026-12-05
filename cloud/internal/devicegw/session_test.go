package devicegw

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// fakeConn is a socket whose writes block until it closes, or never block
// when it is fast.
type fakeConn struct {
	mu       sync.Mutex
	release  chan struct{}
	once     sync.Once
	written  [][]byte
	closed   bool
	closeMsg int
}

func newFakeConn() *fakeConn { return &fakeConn{release: make(chan struct{})} }

func newFastConn() *fakeConn {
	c := newFakeConn()
	c.once.Do(func() { close(c.release) })
	return c
}

func (c *fakeConn) SetWriteDeadline(time.Time) error { return nil }

func (c *fakeConn) WriteMessage(_ int, data []byte) error {
	<-c.release
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("closed")
	}
	c.written = append(c.written, data)
	return nil
}

func (c *fakeConn) WriteControl(t int, data []byte, _ time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t == websocket.CloseMessage && len(data) >= 2 {
		c.closeMsg = int(data[0])<<8 | int(data[1])
	}
	return nil
}

func (c *fakeConn) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.once.Do(func() { close(c.release) })
	return nil
}

func TestASlowDeviceIsDisconnected(t *testing.T) {
	conn := newFakeConn()
	s := newSession("ses_1", "pi_1", 1, "boot", conn)
	go s.writer()

	// The writer is stuck on the first frame; the queue then fills up.
	var err error
	for i := 0; i < sendQueue+2 && err == nil; i++ {
		err = s.enqueue(outgoing{data: []byte("x")})
	}
	if !errors.Is(err, errSlowConsumer) {
		t.Fatalf("enqueue = %v, want errSlowConsumer", err)
	}
	conn.mu.Lock()
	code := conn.closeMsg
	conn.mu.Unlock()
	if code != websocket.CloseTryAgainLater {
		t.Fatalf("close code = %d, want %d", code, websocket.CloseTryAgainLater)
	}
	if err := s.enqueue(outgoing{data: []byte("x")}); !errors.Is(err, errSessionClosed) {
		t.Fatalf("enqueue after close = %v, want errSessionClosed", err)
	}
}

func TestWaitingWritersAreAnsweredOnShutdown(t *testing.T) {
	conn := newFakeConn()
	s := newSession("ses_1", "pi_1", 1, "boot", conn)
	go s.writer()

	results := make(chan error, 3)
	for range 3 {
		go func() { results <- s.write([]byte("x")) }()
	}
	time.Sleep(50 * time.Millisecond) // let them queue behind the stuck write
	s.shutdown(websocket.CloseServiceRestart, "bye")

	for range 3 {
		select {
		case err := <-results:
			if err == nil {
				t.Fatal("a write reported success on a closed socket")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("a writer was left waiting after shutdown")
		}
	}
}

func TestWritesArriveInOrder(t *testing.T) {
	conn := newFastConn()
	s := newSession("ses_1", "pi_1", 1, "boot", conn)
	go s.writer()
	defer s.shutdown(0, "")
	for _, m := range []string{"a", "b", "c"} {
		if err := s.write([]byte(m)); err != nil {
			t.Fatal(err)
		}
	}
	conn.mu.Lock()
	defer conn.mu.Unlock()
	if len(conn.written) != 3 || string(conn.written[0]) != "a" || string(conn.written[2]) != "c" {
		t.Fatalf("written = %q", conn.written)
	}
}

func TestExpiredLiveInputIsDiscardedBeforeSocketWrite(t *testing.T) {
	conn := newFastConn()
	s := newSession("session", "device", 1, "boot", conn)
	defer s.shutdown(0, "")
	go s.writer()
	if err := s.writeUntil([]byte("stale key"), time.Now().Add(-time.Second)); err == nil {
		t.Fatal("expired input reported delivered")
	}
	if err := s.writeUntil([]byte("fresh key"), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	conn.mu.Lock()
	defer conn.mu.Unlock()
	if len(conn.written) != 1 || string(conn.written[0]) != "fresh key" {
		t.Fatalf("writes = %q", conn.written)
	}
}

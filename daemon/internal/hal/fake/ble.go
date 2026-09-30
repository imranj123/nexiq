package fake

import (
	"context"
	"errors"
	"sync"

	"github.com/nexiq/signage/daemon/internal/hal"
)

// BLE is an in-process Bluetooth LE peripheral: tests and nexiq-sim connect
// to what it serves as a phone would.
type BLE struct {
	mu      sync.Mutex
	service *hal.BLEService
	changed chan struct{}
}

// NewBLE returns a radio with nothing published.
func NewBLE() *BLE { return &BLE{changed: make(chan struct{})} }

// ErrNotAdvertising: nothing is published to connect to.
var ErrNotAdvertising = errors.New("fake: no BLE service is advertised")

// Serve implements hal.BLE.
func (b *BLE) Serve(ctx context.Context, s hal.BLEService) error {
	b.set(&s)
	<-ctx.Done()
	b.set(nil)
	return nil
}

func (b *BLE) set(s *hal.BLEService) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.service = s
	close(b.changed)
	b.changed = make(chan struct{})
}

// Advertising is the service published now, or nil.
func (b *BLE) Advertising() *hal.BLEService {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.service
}

// Changed is closed the next time what's published changes.
func (b *BLE) Changed() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.changed
}

// Connect connects a phone to the published service, agreeing mtu.
func (b *BLE) Connect(mtu int) (*Phone, error) {
	s := b.Advertising()
	if s == nil {
		return nil, ErrNotAdvertising
	}
	c := &conn{
		mtu: mtu, done: make(chan struct{}),
		writesIn: make(chan hal.BLEWrite), writes: make(chan hal.BLEWrite),
		notesIn: make(chan hal.BLEWrite), notes: make(chan hal.BLEWrite, 256),
	}
	go forward(c.writesIn, c.writes, c.done)
	go forward(c.notesIn, c.notes, c.done)
	go s.Connect(c)
	return &Phone{service: s, c: c}, nil
}

// forward copies from in to out until done, then closes out. in is never
// closed, so senders only ever race done, never a closed channel.
func forward(in <-chan hal.BLEWrite, out chan<- hal.BLEWrite, done <-chan struct{}) {
	defer close(out)
	for {
		select {
		case <-done:
			return
		case v := <-in:
			select {
			case out <- v:
			case <-done:
				return
			}
		}
	}
}

// Phone is the phone's end of a fake connection.
type Phone struct {
	service *hal.BLEService
	c       *conn
}

// Service is the service the phone connected to.
func (p *Phone) Service() *hal.BLEService { return p.service }

// ReadInfo reads the Info characteristic.
func (p *Phone) ReadInfo() []byte { return p.service.Info() }

// Write writes one GATT value to a characteristic.
func (p *Phone) Write(char string, value []byte) error {
	if len(value) > p.c.mtu-3 {
		return errors.New("fake: value longer than the MTU allows")
	}
	return p.c.send(p.c.writesIn, hal.BLEWrite{Char: char, Value: append([]byte(nil), value...)})
}

// Notifications are the values the screen notifies, in order; closed when
// the connection ends.
func (p *Phone) Notifications() <-chan hal.BLEWrite { return p.c.notes }

// Disconnect drops the connection from the phone's side.
func (p *Phone) Disconnect() { p.c.shut() }

type conn struct {
	mtu      int
	done     chan struct{}
	once     sync.Once
	writesIn chan hal.BLEWrite
	writes   chan hal.BLEWrite
	notesIn  chan hal.BLEWrite
	notes    chan hal.BLEWrite
}

func (c *conn) Writes() <-chan hal.BLEWrite { return c.writes }
func (c *conn) MTU() int                    { return c.mtu }

func (c *conn) Notify(char string, value []byte) error {
	if len(value) > c.mtu-3 {
		return errors.New("fake: notification longer than the MTU allows")
	}
	return c.send(c.notesIn, hal.BLEWrite{Char: char, Value: append([]byte(nil), value...)})
}

func (c *conn) send(ch chan<- hal.BLEWrite, v hal.BLEWrite) error {
	select {
	case <-c.done:
		return errors.New("fake: disconnected")
	case ch <- v:
		return nil
	}
}

func (c *conn) Close() error {
	c.shut()
	return nil
}

func (c *conn) shut() { c.once.Do(func() { close(c.done) }) }

var _ hal.BLE = (*BLE)(nil)

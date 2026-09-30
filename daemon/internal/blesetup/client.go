package blesetup

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Link is a phone's connection to a screen's service (hal/fake.Phone, or a
// radio in a tool).
type Link interface {
	ReadInfo() []byte
	Write(char string, value []byte) error
	Notifications() <-chan hal.BLEWrite
}

// Client is the phone's side of the protocol, for tests and tools: the app
// has its own, in Swift and Kotlin, checked against the same vectors.
type Client struct {
	link Link
	mtu  int
	info InfoDoc
	code string

	seal   *Sealer
	sendMu sync.Mutex

	mu      sync.Mutex
	nextID  int64
	waiting map[int64]chan Reply
	events  chan Reply
	closed  chan struct{}
}

// Dial reads Info, checks the key matches the id, and makes the channel.
func Dial(link Link, mtu int, phone string) (*Client, error) {
	c := &Client{link: link, mtu: mtu, waiting: map[int64]chan Reply{}, events: make(chan Reply, 16), closed: make(chan struct{})}
	if err := json.Unmarshal(link.ReadInfo(), &c.info); err != nil {
		return nil, fmt.Errorf("blesetup: info: %w", err)
	}
	spki, err := base64.StdEncoding.DecodeString(c.info.PublicKey)
	if err != nil || devicewire.DeviceID(spki) != c.info.DeviceID {
		return nil, errors.New("blesetup: the screen's key doesn't match its id")
	}
	hs := make(chan []byte, 4)
	var open *Opener
	var openMu sync.Mutex
	go func() {
		defer close(c.closed)
		var ha, ra Assembler
		for n := range link.Notifications() {
			switch n.Char {
			case hal.CharHandshake:
				if msg, err := ha.Add(n.Value); err == nil && msg != nil {
					hs <- msg
				}
			case hal.CharReply:
				msg, err := ra.Add(n.Value)
				if err != nil || msg == nil {
					continue
				}
				openMu.Lock()
				o := open
				openMu.Unlock()
				if o == nil {
					continue
				}
				plain, err := o.Open(msg)
				if err != nil {
					return
				}
				var r Reply
				if json.Unmarshal(plain, &r) != nil {
					continue
				}
				c.deliver(r)
			}
		}
	}()
	next := func() (handshakeMsg, error) {
		select {
		case raw := <-hs:
			var m handshakeMsg
			return m, json.Unmarshal(raw, &m)
		case <-c.closed:
			return handshakeMsg{}, errors.New("blesetup: the screen hung up")
		case <-time.After(10 * time.Second):
			return handshakeMsg{}, errors.New("blesetup: the screen didn't answer")
		}
	}
	eph, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	pka := eph.PublicKey().Bytes()
	if err := c.send(hal.CharHandshake, mustJSON(handshakeMsg{T: "hello", PK: pka, Phone: phone})); err != nil {
		return nil, err
	}
	commit, err := next()
	if err != nil || commit.T != "commit" {
		return nil, fmt.Errorf("blesetup: expected commit: %w", err)
	}
	if err := VerifyDevice(spki, pka, commit.PK, commit.C, commit.Sig); err != nil {
		return nil, err
	}
	na := make([]byte, NonceSize)
	_, _ = rand.Read(na)
	if err := c.send(hal.CharHandshake, mustJSON(handshakeMsg{T: "nonce", N: na})); err != nil {
		return nil, err
	}
	reveal, err := next()
	if err != nil || reveal.T != "reveal" {
		return nil, fmt.Errorf("blesetup: expected reveal: %w", err)
	}
	if !bytes.Equal(Commitment(pka, commit.PK, reveal.N), commit.C) {
		return nil, errors.New("blesetup: the screen's reveal doesn't match its commitment")
	}
	z, err := Shared(eph, commit.PK)
	if err != nil {
		return nil, err
	}
	keys, err := Derive(z, spki, pka, commit.PK, commit.C, na, reveal.N)
	if err != nil {
		return nil, err
	}
	o, err := NewOpener(keys.DeviceToPhone, DeviceToPhone)
	if err != nil {
		return nil, err
	}
	openMu.Lock()
	open = o
	openMu.Unlock()
	if c.seal, err = NewSealer(keys.PhoneToDevice, PhoneToDevice); err != nil {
		return nil, err
	}
	c.code = keys.Code
	return c, nil
}

// Info is what the screen published.
func (c *Client) Info() InfoDoc { return c.info }

// Code is the 4 digits the TV should be showing.
func (c *Client) Code() string { return c.code }

// Events are the screen's unsolicited records (status changes).
func (c *Client) Events() <-chan Reply { return c.events }

// Call sends op and waits for its reply, decoding the body into out.
func (c *Client) Call(op string, body, out any) error {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan Reply, 1)
	c.waiting[id] = ch
	c.mu.Unlock()
	req := Request{ID: id, Op: op}
	if body != nil {
		req.Body = mustJSON(body)
	}
	c.sendMu.Lock()
	rec := c.seal.Seal(mustJSON(req))
	c.sendMu.Unlock()
	if err := c.send(hal.CharRequest, rec); err != nil {
		return err
	}
	select {
	case r := <-ch:
		if r.Error != nil {
			return &RemoteError{Code: r.Error.Code, Detail: r.Error.Detail}
		}
		if out != nil && r.Body != nil {
			raw, _ := json.Marshal(r.Body)
			return json.Unmarshal(raw, out)
		}
		return nil
	case <-c.closed:
		return errors.New("blesetup: the screen hung up")
	case <-time.After(30 * time.Second):
		return errors.New("blesetup: the screen didn't answer")
	}
}

// Closed is closed when the screen drops the connection.
func (c *Client) Closed() <-chan struct{} { return c.closed }

// RemoteError is an operation the screen refused.
type RemoteError struct{ Code, Detail string }

func (e *RemoteError) Error() string { return "blesetup: " + e.Code + ": " + e.Detail }

func (c *Client) deliver(r Reply) {
	if r.Event != "" {
		select {
		case c.events <- r:
		default:
		}
		return
	}
	c.mu.Lock()
	ch := c.waiting[r.ID]
	delete(c.waiting, r.ID)
	c.mu.Unlock()
	if ch != nil {
		ch <- r
	}
}

func (c *Client) send(char string, msg []byte) error {
	frags, err := Fragment(msg, c.mtu)
	if err != nil {
		return err
	}
	for _, f := range frags {
		if err := c.link.Write(char, f); err != nil {
			return err
		}
	}
	return nil
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

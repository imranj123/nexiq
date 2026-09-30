package devicewire

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Envelope wraps every frame: the protocol version, a unique id (a ULID),
// the message type, when it was sent, what it answers, and its payload.
type Envelope struct {
	V       int             `json:"v"`
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	TS      time.Time       `json:"ts"`
	Re      string          `json:"re,omitempty"`
	Payload json.RawMessage `json:"payload"`
}

// ErrVersion is a frame of another protocol version.
var ErrVersion = errors.New("devicewire: unsupported protocol version")

// Encode builds a frame of type typ carrying payload.
func Encode(typ string, payload any) ([]byte, error) {
	return EncodeReply("", typ, payload)
}

// EncodeReply builds a frame answering the frame with id re.
func EncodeReply(re, typ string, payload any) ([]byte, error) {
	env, err := NewEnvelope(re, typ, payload)
	if err != nil {
		return nil, err
	}
	return json.Marshal(env)
}

// NewEnvelope wraps payload (nil means an empty object) in an envelope with
// a fresh id and the current time.
func NewEnvelope(re, typ string, payload any) (Envelope, error) {
	var body json.RawMessage
	switch p := payload.(type) {
	case nil:
		body = json.RawMessage(`{}`)
	case json.RawMessage:
		body = p
	default:
		b, err := json.Marshal(payload)
		if err != nil {
			return Envelope{}, fmt.Errorf("devicewire: encode %s: %w", typ, err)
		}
		body = b
	}
	return Envelope{V: Version, ID: NewULID(), Type: typ, TS: time.Now().UTC().Truncate(time.Millisecond), Re: re, Payload: body}, nil
}

// Decode parses a frame's envelope. The payload is left raw for Into.
func Decode(data []byte) (Envelope, error) {
	var env Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return Envelope{}, fmt.Errorf("devicewire: decode envelope: %w", err)
	}
	if env.V != Version {
		return Envelope{}, fmt.Errorf("%w: %d", ErrVersion, env.V)
	}
	if env.Type == "" || env.ID == "" {
		return Envelope{}, errors.New("devicewire: envelope lacks a type or an id")
	}
	return env, nil
}

// Into decodes the payload into dst. Unknown fields are ignored, so a newer
// peer's additions don't break an older one.
func (e Envelope) Into(dst any) error {
	if len(e.Payload) == 0 {
		return json.Unmarshal([]byte(`{}`), dst)
	}
	if err := json.Unmarshal(e.Payload, dst); err != nil {
		return fmt.Errorf("devicewire: decode %s payload: %w", e.Type, err)
	}
	return nil
}

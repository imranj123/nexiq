package api

import (
	"bytes"
	"encoding/json"
	"reflect"

	"github.com/danielgtaylor/huma/v2"
)

// Nullable is a PATCH field that distinguishes "leave it" (absent), "clear
// it" (null) and "set it" (a value). Use it with `json:",omitzero"`.
type Nullable[T any] struct {
	Set   bool // the field was present
	Null  bool // it was null
	Value T
}

// IsZero reports an absent field, so omitzero drops it when re-encoding.
func (n Nullable[T]) IsZero() bool { return !n.Set }

// UnmarshalJSON implements json.Unmarshaler.
func (n *Nullable[T]) UnmarshalJSON(b []byte) error {
	n.Set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		n.Null = true
		return nil
	}
	return json.Unmarshal(b, &n.Value)
}

// MarshalJSON implements json.Marshaler.
func (n Nullable[T]) MarshalJSON() ([]byte, error) {
	if n.Null {
		return []byte("null"), nil
	}
	return json.Marshal(n.Value)
}

// Schema implements huma.SchemaProvider: T's schema, also allowing null.
func (n Nullable[T]) Schema(r huma.Registry) *huma.Schema {
	s := huma.SchemaFromType(r, reflect.TypeFor[T]())
	if s.Ref != "" {
		return &huma.Schema{OneOf: []*huma.Schema{s, {Type: "null"}}}
	}
	c := *s
	c.Nullable = true
	return &c
}

// Package ids generates the prefixed identifiers used across the control plane.
package ids

import (
	"crypto/rand"
	"encoding/hex"
)

// New returns an id of the form "<prefix>_<12 lowercase hex chars>".
func New(prefix string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic("ids: entropy source failed: " + err.Error())
	}
	return prefix + "_" + hex.EncodeToString(b)
}

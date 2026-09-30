package devicewire

import (
	"crypto/rand"
	"strings"
)

// Pairing codes are 8 Crockford base32 characters (40 bits), shown as
// XXXX-XXXX. People read them off a TV and type them, so decoding forgives
// the usual confusions: case, dashes and spaces, I and L for 1, O for 0.

// CodeLength is a pairing code's length without its dash.
const CodeLength = 8

// NewCode returns a random pairing code, without its dash.
func NewCode() string {
	var b [5]byte
	_, _ = rand.Read(b[:])
	v := uint64(b[0])<<32 | uint64(b[1])<<24 | uint64(b[2])<<16 | uint64(b[3])<<8 | uint64(b[4])
	out := make([]byte, CodeLength)
	for i := CodeLength - 1; i >= 0; i-- {
		out[i] = crockford[v&31]
		v >>= 5
	}
	return string(out)
}

// NormalizeCode turns what someone typed into a code, or "" if it can't be
// one.
func NormalizeCode(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch r {
		case '-', ' ':
			continue
		case 'I', 'L':
			r = '1'
		case 'O':
			r = '0'
		}
		if r > 0x7f || !isCrockford(byte(r)) {
			return ""
		}
		b.WriteRune(r)
	}
	if b.Len() != CodeLength {
		return ""
	}
	return b.String()
}

// FormatCode shows a code as XXXX-XXXX.
func FormatCode(code string) string {
	if len(code) != CodeLength {
		return code
	}
	return code[:4] + "-" + code[4:]
}

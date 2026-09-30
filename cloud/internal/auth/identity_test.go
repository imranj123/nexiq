package auth

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

// RFC 6238 appendix B (SHA1), cut to the six digits apps use.
func TestTOTPMatchesRFC6238(t *testing.T) {
	secret := b32.EncodeToString([]byte("12345678901234567890"))
	for _, v := range []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	} {
		got, err := TOTPCode(secret, TOTPStep(time.Unix(v.unix, 0)))
		if err != nil || got != v.want {
			t.Errorf("T=%d: got %s (%v), want %s", v.unix, got, err, v.want)
		}
	}
}

func TestVerifyTOTP(t *testing.T) {
	secret, err := NewTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	step := TOTPStep(now)
	for d, want := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		code, _ := TOTPCode(secret, step+d)
		got, ok := VerifyTOTP(secret, code, now)
		if ok != want || (ok && got != step+d) {
			t.Errorf("drift %d: ok=%v step=%d", d, ok, got)
		}
	}
	code, _ := TOTPCode(secret, step)
	if _, ok := VerifyTOTP(secret, code[:3]+" "+code[3:], now); !ok {
		t.Error("a code with a space in it")
	}
	for _, bad := range []string{"", "12345", "1234567", "abcdef"} {
		if _, ok := VerifyTOTP(secret, bad, now); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	uri := TOTPURI("NEXIQ", "ada@acme.test", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/NEXIQ:ada@acme.test?") || !strings.Contains(uri, "secret="+secret) {
		t.Errorf("uri %s", uri)
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, err := NewRecoveryCodes(10)
	if err != nil || len(codes) != 10 {
		t.Fatal(codes, err)
	}
	seen := map[string]bool{}
	for _, c := range codes {
		if len(c) != 12 || c[4] != '-' || c[9] != '-' || seen[c] {
			t.Fatalf("code %q", c)
		}
		seen[c] = true
	}
	if HashRecoveryCode(codes[0]) != HashRecoveryCode(" "+strings.ToUpper(strings.ReplaceAll(codes[0], "-", ""))+" ") {
		t.Error("typing variations hash differently")
	}
	if HashRecoveryCode(codes[0]) == HashRecoveryCode(codes[1]) {
		t.Error("two codes hash alike")
	}
}

func TestSecretBox(t *testing.T) {
	oldKey, newKey := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	old, err := NewSecretBox(oldKey)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := old.Seal("JBSWY3DPEHPK3PXP", "totp")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "JBSWY3DP") {
		t.Fatal("the plaintext shows")
	}
	if got, err := old.Open(sealed, "totp"); err != nil || got != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("Open: %q %v", got, err)
	}
	if _, err := old.Open(sealed, "other"); !errors.Is(err, ErrSealed) {
		t.Fatal("opened with another purpose")
	}
	// After rotation the old value still opens; new values use the new key.
	rotated, _ := NewSecretBox(newKey, oldKey)
	if got, err := rotated.Open(sealed, "totp"); err != nil || got != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("rotated Open: %q %v", got, err)
	}
	fresh, _ := rotated.Seal("x", "totp")
	if _, err := old.Open(fresh, "totp"); !errors.Is(err, ErrSealed) {
		t.Fatal("the old box opened a value sealed under the new key")
	}
	tampered := sealed[:len(sealed)-2] + "AA"
	if _, err := old.Open(tampered, "totp"); !errors.Is(err, ErrSealed) {
		t.Fatal("opened a tampered value")
	}
	if _, err := NewSecretBox([]byte("short")); err == nil {
		t.Fatal("accepted a short key")
	}
}

func TestPasswordPolicyAndRehash(t *testing.T) {
	for pw, ok := range map[string]bool{
		"short":                          false,
		"ada@acme.test":                  false,
		"aaaaaaaaaaaaaaaa":               false,
		"correct horse battery":          true,
		strings.Repeat("x", 1000) + "yz": true,
		strings.Repeat("xy", 600):        false,
	} {
		if err := CheckPassword(pw, "ada@acme.test"); (err == nil) != ok {
			t.Errorf("%.20q: %v", pw, err)
		}
	}
	if err := CheckPassword("ADA@acme.test", "ada@acme.test"); err == nil {
		t.Error("the email address in another case")
	}
	current, _ := HashPassword("correct horse battery")
	if NeedsRehash(current) {
		t.Error("a current hash needs rehashing")
	}
	if !NeedsRehash("$argon2id$v=19$m=16384,t=1,p=4$c2FsdA$aGFzaA") || !NeedsRehash("garbage") {
		t.Error("a weak or malformed hash does not need rehashing")
	}
}

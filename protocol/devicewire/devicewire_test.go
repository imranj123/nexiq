package devicewire_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/protocol/devicewire"
	"github.com/nexiq/signage/protocol/devicewire/fixtures"
	"github.com/nexiq/signage/protocol/devicewire/wiretest"
)

func readFixtures(t *testing.T) map[string][]string {
	t.Helper()
	names, err := fs.Glob(fixtures.FS, "*/*.json")
	if err != nil {
		t.Fatal(err)
	}
	by := map[string][]string{}
	for _, n := range names {
		dir := path.Dir(n)
		by[dir] = append(by[dir], n)
	}
	return by
}

func TestEveryTypeHasASchemaAndFixtures(t *testing.T) {
	by := readFixtures(t)
	for _, typ := range devicewire.Types {
		var valid, invalid bool
		for _, n := range by[typ] {
			valid = valid || strings.HasPrefix(path.Base(n), "valid-")
			invalid = invalid || strings.HasPrefix(path.Base(n), "invalid-")
		}
		if !valid || !invalid {
			t.Errorf("%s needs a valid and an invalid fixture", typ)
		}
		if _, ok := devicewire.Payloads[typ]; !ok {
			t.Errorf("%s has no Go payload type", typ)
		}
		if err := wiretest.Check(typ, []byte(`{}`)); err != nil && strings.Contains(err.Error(), "no schema") {
			t.Errorf("%s has no schema", typ)
		}
	}
	if len(devicewire.Payloads) != len(devicewire.Types) {
		t.Errorf("%d payload types for %d message types", len(devicewire.Payloads), len(devicewire.Types))
	}
}

func TestFixturesMatchTheSchemas(t *testing.T) {
	for dir, names := range readFixtures(t) {
		schema := "envelope"
		if dir == "manifest" {
			schema = "manifest"
		}
		for _, n := range names {
			raw, err := fixtures.FS.ReadFile(n)
			if err != nil {
				t.Fatal(err)
			}
			err = wiretest.Check(schema, raw)
			if strings.HasPrefix(path.Base(n), "valid-") && err != nil {
				t.Errorf("%s: %v", n, err)
			}
			if strings.HasPrefix(path.Base(n), "invalid-") && err == nil {
				t.Errorf("%s passes the schema", n)
			}
		}
	}
}

// Every valid fixture decodes into its Go type without unknown fields and
// encodes back to a frame the schemas accept: the Go types and the schemas
// describe the same messages.
func TestGoTypesRoundTripTheFixtures(t *testing.T) {
	for dir, names := range readFixtures(t) {
		for _, n := range names {
			if !strings.HasPrefix(path.Base(n), "valid-") {
				continue
			}
			raw, _ := fixtures.FS.ReadFile(n)
			if dir == "manifest" {
				var m devicewire.Manifest
				strict(t, n, raw, &m)
				out, _ := json.Marshal(m)
				wiretest.Manifest(t, out)
				continue
			}
			env, err := devicewire.Decode(raw)
			if err != nil {
				t.Fatalf("%s: %v", n, err)
			}
			if !devicewire.ValidULID(env.ID) {
				t.Errorf("%s: id %q is not a ULID", n, env.ID)
			}
			p := devicewire.Payloads[env.Type]()
			strict(t, n, env.Payload, p)
			out, err := devicewire.EncodeReply(env.Re, env.Type, p)
			if err != nil {
				t.Fatal(err)
			}
			wiretest.Frame(t, out)
		}
	}
}

func strict(t *testing.T, name string, raw []byte, dst any) {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func TestEncodeMakesValidFrames(t *testing.T) {
	raw, err := devicewire.Encode(devicewire.TypePairingCodeRequest, nil)
	if err != nil {
		t.Fatal(err)
	}
	wiretest.Frame(t, raw)
	if err := wiretest.Check("envelope", []byte(`{"v":1,"id":"x","type":"goaway","ts":"now","payload":{}}`)); err == nil {
		t.Fatal("a malformed frame passes")
	}
	if _, err := devicewire.Decode([]byte(`{"v":2,"id":"01J8ZQ4X3N5VX2E7M9K0AB0000","type":"goaway","payload":{}}`)); err == nil {
		t.Fatal("a v2 frame decodes")
	}
}

func TestDeviceIdentity(t *testing.T) {
	key, err := devicewire.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	spki, _ := devicewire.PublicDER(key)
	id := devicewire.DeviceID(spki)
	if !devicewire.ValidDeviceID(id) {
		t.Fatalf("id %q", id)
	}
	nonce := []byte("0123456789abcdef0123456789abcdef")
	sig, err := devicewire.SignHello(key, nonce, id, "Devices.NEXIQ.app")
	if err != nil {
		t.Fatal(err)
	}
	if err := devicewire.VerifyHello(spki, nonce, id, "devices.nexiq.app", sig); err != nil {
		t.Fatalf("verify: %v", err)
	}
	other, _ := devicewire.NewKey()
	otherSPKI, _ := devicewire.PublicDER(other)
	for name, err := range map[string]error{
		"another host":  devicewire.VerifyHello(spki, nonce, id, "devices.evil.test", sig),
		"another nonce": devicewire.VerifyHello(spki, []byte("x"), id, "devices.nexiq.app", sig),
		"another key":   devicewire.VerifyHello(otherSPKI, nonce, id, "devices.nexiq.app", sig),
		"another id":    devicewire.VerifyHello(otherSPKI, nonce, devicewire.DeviceID(otherSPKI), "devices.nexiq.app", sig),
		"not a key":     devicewire.VerifyHello([]byte("junk"), nonce, id, "devices.nexiq.app", sig),
	} {
		if err == nil {
			t.Errorf("%s verifies", name)
		}
	}
}

// The id is the start of the lowercase base32 of the key's SHA-256: pinned
// here, so a change to the derivation can't slip through.
func TestDeviceIDVector(t *testing.T) {
	spki, _ := base64.StdEncoding.DecodeString("MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEAQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyAhIiMkJSYnKCkqKywtLi8wMTIzNDU2Nzg5Ojs8PT4/QA==")
	got := devicewire.DeviceID(spki)
	if got != "cvmlefwxx7jt253vyrk5" {
		t.Fatalf("DeviceID = %q", got)
	}
}

func TestULIDsSortByTime(t *testing.T) {
	var ids []string
	for range 20 {
		ids = append(ids, devicewire.NewULID())
		time.Sleep(time.Millisecond)
	}
	if !sort.StringsAreSorted(ids) {
		t.Fatalf("not sorted: %v", ids)
	}
	for _, id := range ids {
		if !devicewire.ValidULID(id) {
			t.Fatalf("invalid %q", id)
		}
	}
}

func TestPairingCodes(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		c := devicewire.NewCode()
		if devicewire.NormalizeCode(c) != c || seen[c] {
			t.Fatalf("code %q", c)
		}
		seen[c] = true
	}
	for in, want := range map[string]string{
		"7kq4-m2xp":  "7KQ4M2XP",
		"7KQ4 M2XP":  "7KQ4M2XP",
		"OIL0-0000":  "0110" + "0000",
		"7KQ4-M2X":   "",
		"7KQ4-M2XU":  "",
		"7KQ4-M2XPé": "",
	} {
		if got := devicewire.NormalizeCode(in); got != want {
			t.Errorf("NormalizeCode(%q) = %q, want %q", in, got, want)
		}
	}
	if devicewire.FormatCode("7KQ4M2XP") != "7KQ4-M2XP" {
		t.Fatal("FormatCode")
	}
}

func TestManifestETagIgnoresVersionAndTime(t *testing.T) {
	raw, _ := fixtures.FS.ReadFile("manifest/valid-full.json")
	var a devicewire.Manifest
	_ = json.Unmarshal(raw, &a)
	b := a
	b.Version, b.GeneratedAt, b.ETag = 99, time.Now(), "x"
	ea, _ := a.ContentETag()
	eb, _ := b.ContentETag()
	if ea != eb {
		t.Fatal("etag depends on version or time")
	}
	b.Default = devicewire.Target{Kind: devicewire.TargetNone}
	if ec, _ := b.ContentETag(); ec == ea {
		t.Fatal("etag ignores the program")
	}
}

func TestCommandsAndPhasesMatchTheSchemas(t *testing.T) {
	for _, name := range devicewire.Commands {
		c := devicewire.Command{CommandID: "c", Name: name, ExpiresAt: time.Now()}
		if name == devicewire.CommandManagementApprove {
			c.Args = json.RawMessage(`{"grant":"` + strings.Repeat("a", 100) + `"}`)
		}
		raw, _ := devicewire.Encode(devicewire.TypeCommand, c)
		wiretest.Frame(t, raw)
	}
	for _, p := range devicewire.OtaPhases {
		raw, _ := devicewire.Encode(devicewire.TypeOtaState, devicewire.OtaState{Phase: p})
		wiretest.Frame(t, raw)
	}
	if !slices.Contains(devicewire.Types, devicewire.TypeHello) {
		t.Fatal("Types")
	}
}

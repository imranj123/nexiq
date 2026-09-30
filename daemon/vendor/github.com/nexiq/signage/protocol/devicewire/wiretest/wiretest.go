// Package wiretest checks frames against the protocol's JSON Schemas. It is
// for tests: the cloud's and the daemon's tests pass every frame they send
// through Frame, so neither can drift from the contract.
package wiretest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"sync"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/nexiq/signage/protocol/devicewire/schemas"
)

var compiled = sync.OnceValues(func() (map[string]*jsonschema.Schema, error) {
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	names, err := fs.Glob(schemas.FS, "*.schema.json")
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		b, err := schemas.FS.ReadFile(n)
		if err != nil {
			return nil, err
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		if err := c.AddResource(schemas.Base+n, doc); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
	}
	out := map[string]*jsonschema.Schema{}
	for _, n := range names {
		s, err := c.Compile(schemas.Base + n)
		if err != nil {
			return nil, fmt.Errorf("compile %s: %w", n, err)
		}
		out[n] = s
	}
	return out, nil
})

// Check validates raw JSON against the named schema ("envelope",
// "manifest", "hello", …) and returns why it fails, or nil.
func Check(schema string, raw []byte) error {
	all, err := compiled()
	if err != nil {
		return err
	}
	s, ok := all[schema+".schema.json"]
	if !ok {
		return fmt.Errorf("wiretest: no schema %q", schema)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("wiretest: not JSON: %w", err)
	}
	if err := s.Validate(doc); err != nil {
		// %#v lists every failing keyword and where, not only the first line.
		return fmt.Errorf("%#v", err) //nolint:errorlint // a detailed report, not a wrapped cause
	}
	return nil
}

// Frame fails the test unless raw is a valid frame (envelope and payload).
func Frame(t testing.TB, raw []byte) {
	t.Helper()
	if err := Check("envelope", raw); err != nil {
		t.Fatalf("frame breaks the device protocol: %v\n%s", err, indent(raw))
	}
}

// Manifest fails the test unless raw is a valid manifest.
func Manifest(t testing.TB, raw []byte) {
	t.Helper()
	if err := Check("manifest", raw); err != nil {
		t.Fatalf("manifest breaks the device protocol: %v\n%s", err, indent(raw))
	}
}

func indent(raw []byte) string {
	var b bytes.Buffer
	if json.Indent(&b, raw, "", "  ") != nil {
		return string(raw)
	}
	return b.String()
}

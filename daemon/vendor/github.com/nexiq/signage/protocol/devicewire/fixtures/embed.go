// Package fixtures embeds example frames: fixtures/<type>/valid-*.json must
// pass the schemas, invalid-*.json must not.
package fixtures

import "embed"

// FS holds the fixtures, as <type>/<valid|invalid>-<name>.json.
//
//go:embed */*.json
var FS embed.FS

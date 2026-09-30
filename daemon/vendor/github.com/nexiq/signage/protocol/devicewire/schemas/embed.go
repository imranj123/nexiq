// Package schemas embeds the protocol's JSON Schemas (draft 2020-12).
package schemas

import "embed"

// FS holds every *.schema.json, by file name.
//
//go:embed *.schema.json
var FS embed.FS

// Base is the URI every schema's $id starts with.
const Base = "https://nexiq.app/schemas/device/v1/"

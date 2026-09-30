// Package features says which product features an organization may use:
// its plan's (copied onto the organization with its other entitlements),
// plus any a platform administrator turned on for it. Features
// still being built are off on every plan and reach pilot organizations
// only that way.
package features

import "slices"

// The features that can be switched per organization.
const (
	// Walls are video walls: one picture across a grid of screens. Off until
	// playback is frame-synchronised (P6).
	Walls = "walls"
	// Mesh mirrors content to on-premises servers. Off until built out.
	Mesh = "mesh"
)

// All lists every feature, for validation and the platform console.
var All = []string{Walls, Mesh}

// Of returns the features an organization whose plan includes planFeatures,
// with extra turned on, may use: sorted, without duplicates, only known
// ones.
func Of(planFeatures, extra []string) []string {
	out := []string{}
	for _, f := range All {
		if slices.Contains(planFeatures, f) || slices.Contains(extra, f) {
			out = append(out, f)
		}
	}
	return out
}

// Known reports whether f is a feature.
func Known(f string) bool { return slices.Contains(All, f) }

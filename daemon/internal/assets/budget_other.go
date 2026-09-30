//go:build !linux

package assets

// DefaultBudget is unlimited off Linux (development machines).
func DefaultBudget(string) int64 { return 0 }

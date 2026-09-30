//go:build !linux

package ota

// freeBytes is unknown off Linux (development machines).
func freeBytes(string) int64 { return -1 }

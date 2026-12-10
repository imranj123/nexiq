// Package manifest fetches the device's manifest from the cloud and keeps
// the last good one on the data partition, so the screen plays what it
// last knew when the network is gone.
package manifest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/nexiq/signage/daemon/internal/fsutil"
	"github.com/nexiq/signage/protocol/devicewire"
)

// FileName is the manifest's file in the data directory.
const FileName = "manifest.json"

// maxBytes caps a manifest download.
const maxBytes = 16 << 20

// Fetch errors.
var (
	// ErrUnauthorized: the access token was refused (it expired, or the
	// socket that issued it is gone). The next welcome brings a new one.
	ErrUnauthorized = errors.New("manifest: the access token was refused")
	// ErrUnclaimed: the device belongs to no organization.
	ErrUnclaimed = errors.New("manifest: the device is not claimed")
)

// Store holds the current manifest. It is safe for concurrent use.
type Store struct {
	path string
	mu   sync.RWMutex
	m    *devicewire.Manifest
	raw  []byte
}

// Open loads dir/manifest.json if there is one. A file that doesn't parse
// is ignored (the next fetch replaces it).
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, FileName)}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}
	var m devicewire.Manifest
	if json.Unmarshal(raw, &m) == nil && m.V == devicewire.Version && m.Outputs.Valid() {
		s.m, s.raw = &m, raw
	}
	return s, nil
}

// Current is the manifest in use, or nil.
func (s *Store) Current() *devicewire.Manifest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.m
}

// Raw is the current manifest as the cloud sent it, or nil.
func (s *Store) Raw() []byte {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.raw
}

// Save makes raw the current manifest, on disk first.
func (s *Store) Save(raw []byte) (*devicewire.Manifest, error) {
	var m devicewire.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if m.V != devicewire.Version {
		return nil, fmt.Errorf("manifest: version %d is not supported", m.V)
	}
	if !m.Outputs.Valid() {
		return nil, errors.New("manifest: invalid output assignments")
	}
	if err := fsutil.WriteFileAtomic(s.path, raw, 0o600); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m, s.raw = &m, raw
	return &m, nil
}

// SetVersion records that the cloud's manifest version v has the current
// content (a fetch answered 304).
func (s *Store) SetVersion(v int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil || s.m.Version == v {
		return nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(s.raw, &doc); err != nil {
		return err
	}
	doc["version"], _ = json.Marshal(v)
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if err := fsutil.WriteFileAtomic(s.path, raw, 0o600); err != nil {
		return err
	}
	m := *s.m
	m.Version = v
	s.m, s.raw = &m, raw
	return nil
}

// Clear forgets the manifest (the device was released).
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m, s.raw = nil, nil
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Fetch asks base (https://devices.example) for the device's manifest. With
// etag set, an unchanged manifest answers notModified and no body.
func Fetch(ctx context.Context, client *http.Client, base, token, etag string) (raw []byte, notModified bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/device/manifest", nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotModified:
		return nil, true, nil
	case http.StatusUnauthorized:
		return nil, false, ErrUnauthorized
	case http.StatusForbidden:
		return nil, false, ErrUnclaimed
	default:
		return nil, false, fmt.Errorf("manifest: HTTP %d", resp.StatusCode)
	}
	raw, err = io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, false, err
	}
	if len(raw) > maxBytes {
		return nil, false, errors.New("manifest: too large")
	}
	return raw, false, nil
}

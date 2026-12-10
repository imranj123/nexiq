// Package state is what the daemon remembers between boots, apart from its
// key (internal/identity), the manifest (internal/manifest) and the play
// journal (internal/pop): the screen's settings, whether it is claimed, and
// how far setup got. It holds no credential and no cloud address: the key
// proves who the device is, and the image fixes which cloud it talks to.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/nexiq/signage/daemon/internal/fsutil"
)

// FileName is the state's file in the data directory.
const FileName = "state.json"

// ErrCorrupt reports that state.json could not be read; it was moved aside
// and the device starts from defaults (it keeps its key, so the cloud still
// knows it, and the welcome restores what the cloud holds).
var ErrCorrupt = errors.New("state: state.json was unreadable and has been reset")

// State is the device's remembered settings.
type State struct {
	// Name is what the cloud calls the screen (or what setup named it).
	Name string `json:"name"`
	// Claimed, OrgID and OrgName are what the last welcome said.
	Claimed bool   `json:"claimed"`
	OrgID   string `json:"org_id,omitempty"`
	OrgName string `json:"org_name,omitempty"`
	// Timezone is the device's IANA zone: the cloud's, else setup's.
	Timezone string `json:"timezone,omitempty"`
	// Region and Language are chosen on the TV at first boot.
	Region   string `json:"region"`
	Language string `json:"language"`
	// SetupDone: the TV's first-run screens are finished.
	SetupDone bool `json:"setup_done"`
	// Provisioned: the device has reached the cloud at least once, so the
	// setup network stays off unless someone at the screen asks for it.
	Provisioned bool `json:"provisioned"`
	// SetupPSK is the setup network's passphrase: made once, shown on the TV.
	SetupPSK string `json:"setup_psk,omitempty"`
	// ClaimIntent is a phone's claim intent, handed over in provisioning and
	// presented in the next hello.
	ClaimIntent string `json:"claim_intent,omitempty"`
	// BLEBeaconKey and BLEOwner are the last welcome's Bluetooth settings:
	// kept, so a claimed screen that lost its network can still be reached
	// by its organization's phones (protocol/ble-setup.md).
	BLEBeaconKey string `json:"ble_beacon_key,omitempty"` // base64: keeps State comparable
	BLEOwner     bool   `json:"ble_owner,omitempty"`
	// HideHome and HideTopShelf are Home's preferences on the TV (shown
	// unless set), kept as "hide" so a state from before them means shown.
	HideHome     bool `json:"hide_home,omitempty"`
	HideTopShelf bool `json:"hide_top_shelf,omitempty"`
	// ManagedHome caches the last authoritative Home preferences for offline use.
	ManagedHome string `json:"managed_home,omitempty"`
	HomeVersion int64  `json:"home_version,omitempty"`
}

// Defaults is the state of a device fresh from the factory.
func Defaults() State {
	return State{Name: "NEXIQ Display", Region: "GB", Language: "en_GB"}
}

// Store keeps State in dir/state.json. It is safe for concurrent use.
type Store struct {
	path string
	mu   sync.RWMutex
	s    State
}

// Open reads dir/state.json, or starts from Defaults when there is none. An
// unreadable file is moved aside and Open returns a working Store with
// ErrCorrupt.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	st := &Store{path: filepath.Join(dir, FileName), s: Defaults()}
	raw, err := os.ReadFile(st.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return st, nil
	case err != nil:
		return nil, err
	}
	s := Defaults()
	if jerr := json.Unmarshal(raw, &s); jerr != nil {
		aside := st.path + ".unreadable-" + time.Now().UTC().Format("20060102T150405Z")
		if rerr := os.Rename(st.path, aside); rerr != nil {
			return nil, fmt.Errorf("state: move aside an unreadable file: %w", rerr)
		}
		return st, fmt.Errorf("%w: %w", ErrCorrupt, jerr)
	}
	st.s = s
	return st, nil
}

// Get returns a copy of the state.
func (st *Store) Get() State {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.s
}

// Update changes the state and writes it out; if the write fails the change
// is undone. It reports whether anything changed.
func (st *Store) Update(fn func(*State)) (bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	prev := st.s
	fn(&st.s)
	if st.s == prev {
		return false, nil
	}
	b, err := json.MarshalIndent(st.s, "", "  ")
	if err == nil {
		err = fsutil.WriteFileAtomic(st.path, b, 0o600)
	}
	if err != nil {
		st.s = prev
		return false, err
	}
	return true, nil
}

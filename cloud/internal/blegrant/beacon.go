package blegrant

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/store"
)

// beaconPurpose binds the sealed key to its use.
const beaconPurpose = "ble-beacon"

// BeaconKey is an organization's beacon key (32 bytes), made the first time
// it's asked for, and whether its screens offer the owner service.
func BeaconKey(ctx context.Context, st *store.Store, box *auth.SecretBox, orgID string) ([]byte, bool, error) {
	fresh := make([]byte, 32)
	if _, err := rand.Read(fresh); err != nil {
		return nil, false, err
	}
	sealed, err := box.Seal(base64.StdEncoding.EncodeToString(fresh), beaconPurpose)
	if err != nil {
		return nil, false, err
	}
	b, err := st.EnsureOrgBLE(ctx, orgID, sealed)
	if err != nil {
		return nil, false, err
	}
	plain, err := box.Open(b.SealedBeaconKey, beaconPurpose)
	if err != nil {
		return nil, false, fmt.Errorf("blegrant: open the beacon key: %w", err)
	}
	key, err := base64.StdEncoding.DecodeString(plain)
	if err != nil || len(key) != 32 {
		return nil, false, fmt.Errorf("blegrant: the beacon key is malformed")
	}
	return key, b.OwnerService, nil
}

package devicegw

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/protocol/devicewire"
)

// AccessTTL is how long a device's access token lasts; the gateway sends a
// fresh one before it expires.
const AccessTTL = time.Hour

const accessPurpose = "nexiq-device-access-v1"

// ErrBadToken is an access token that is malformed, forged or expired.
var ErrBadToken = errors.New("devicegw: invalid access token")

// AccessTokens mints and checks the tokens devices use for HTTPS calls
// (the manifest). A token is the device id and expiry, sealed with the data
// key: nothing is stored, any replica can check it, and rotating the key
// (NEXIQ_DATA_KEY_PREVIOUS) keeps old tokens valid until they expire.
type AccessTokens struct {
	box *auth.SecretBox
	ttl time.Duration
	now func() time.Time
}

// NewAccessTokens returns tokens sealed with box.
func NewAccessTokens(box *auth.SecretBox) *AccessTokens {
	return &AccessTokens{box: box, ttl: AccessTTL, now: time.Now}
}

// Mint returns a token for deviceID.
func (a *AccessTokens) Mint(deviceID string) (devicewire.AccessToken, error) {
	exp := a.now().Add(a.ttl).UTC().Truncate(time.Second)
	tok, err := a.box.Seal(deviceID+"|"+strconv.FormatInt(exp.Unix(), 10), accessPurpose)
	if err != nil {
		return devicewire.AccessToken{}, err
	}
	return devicewire.AccessToken{Token: tok, ExpiresAt: exp}, nil
}

// Verify returns the device a token was minted for.
func (a *AccessTokens) Verify(token string) (string, error) {
	plain, err := a.box.Open(token, accessPurpose)
	if err != nil {
		return "", ErrBadToken
	}
	id, exp, ok := strings.Cut(plain, "|")
	unix, err := strconv.ParseInt(exp, 10, 64)
	if !ok || err != nil || !devicewire.ValidDeviceID(id) || !a.now().Before(time.Unix(unix, 0)) {
		return "", ErrBadToken
	}
	return id, nil
}

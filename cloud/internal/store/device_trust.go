package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/ids"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Device protocol v1 trust (ADR 0006): a device is its P-256 key; the cloud
// issues its pairing code and claim link; an organization claims it by
// code, by link, or through a claim intent a phone minted beforehand.

// How long pairing codes and claim intents last.
const (
	PairingTTL     = 15 * time.Minute
	ClaimIntentTTL = 30 * time.Minute
)

// Enrollment policies.
const (
	// EnrollTOFU admits any key the first time it is seen.
	EnrollTOFU = "tofu"
	// EnrollAllowlist admits only units registered in inventory by their key.
	EnrollAllowlist = "allowlist"
)

// Trust errors.
var (
	// ErrNotEnrolled: allowlist enrollment, and the key is not in inventory.
	ErrNotEnrolled = errors.New("store: this device is not in inventory")
	// ErrKeyMismatch: a device row holds another key than the one presented.
	ErrKeyMismatch = errors.New("store: the device's key does not match")
	// ErrRetired: the unit is retired.
	ErrRetired = errors.New("store: the unit is retired")
	// ErrNotClaimable: the device is claimed, shipped to another
	// organization, or retired.
	ErrNotClaimable = errors.New("store: device is not claimable")
	// ErrPairingRateLimited: the device asked for too many codes.
	ErrPairingRateLimited = errors.New("store: too many pairing codes")
)

// DeviceTrust is what the gateway needs to welcome a device.
type DeviceTrust struct {
	ID               string
	OrgID            string
	OrgName          string
	Name             string
	Status           string
	Timezone         string
	PublicKey        []byte
	ManifestVersion  int64
	ManifestETag     string
	PopAckedSeq      int64
	CloneSuspectedAt *time.Time
}

// Claimed reports whether an organization holds the device.
func (d *DeviceTrust) Claimed() bool { return d.OrgID != "" && d.Status == DeviceActive }

const trustColumns = `d.id, COALESCE(d.org_id, ''), COALESCE(o.name, ''), d.name, d.status, d.timezone,
	d.public_key, d.manifest_version, d.manifest_etag, d.pop_acked_seq, d.clone_suspected_at`

func scanTrust(row pgx.Row) (*DeviceTrust, error) {
	var d DeviceTrust
	err := row.Scan(&d.ID, &d.OrgID, &d.OrgName, &d.Name, &d.Status, &d.Timezone,
		&d.PublicKey, &d.ManifestVersion, &d.ManifestETag, &d.PopAckedSeq, &d.CloneSuspectedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &d, err
}

// DeviceTrustByID loads a device for the gateway.
func (s *Store) DeviceTrustByID(ctx context.Context, id string) (*DeviceTrust, error) {
	return scanTrust(s.db.QueryRow(ctx,
		`SELECT `+trustColumns+` FROM devices d LEFT JOIN organizations o ON o.id = d.org_id WHERE d.id = $1`, id))
}

// Enrollment is what a device reports about itself in hello.
type Enrollment struct {
	PublicKey []byte // DER SubjectPublicKeyInfo, already verified
	Board     string
	Timezone  string
	Versions  any
	Slot      string
	// Compatible is RAUC's compatible string; Capabilities what the device
	// can do ("ota" for updates).
	Compatible   string
	Capabilities []string
	// SealingKey is its Wi-Fi sealing key (base64 DER SPKI), or "".
	SealingKey string
}

// EnrollDevice returns the device whose key this is, first recording it
// when policy allows. The id derives from the key, so a device can only
// ever enroll as itself.
func (s *Store) EnrollDevice(ctx context.Context, e Enrollment, policy string) (*DeviceTrust, error) {
	id := devicewire.DeviceID(e.PublicKey)
	versions, err := jsonOrEmpty(e.Versions)
	if err != nil {
		return nil, err
	}
	d, err := s.DeviceTrustByID(ctx, id)
	switch {
	case errors.Is(err, ErrNotFound):
		if policy == EnrollAllowlist {
			return nil, ErrNotEnrolled
		}
		if _, err := s.db.Exec(ctx,
			`INSERT INTO devices (id, public_key, model, board, status, enrolled_at, timezone, versions, slot, last_seen,
			                      compatible, capabilities, sealing_key)
			 VALUES ($1, $2, $3, $3, $4, now(), $5, $6, $7, now(), $8, $9, $10)
			 ON CONFLICT (id) DO NOTHING`,
			id, e.PublicKey, e.Board, DeviceUnassigned, e.Timezone, versions, e.Slot, e.Compatible, nonNilStrings(e.Capabilities),
			e.SealingKey); err != nil {
			return nil, err
		}
		return s.DeviceTrustByID(ctx, id)
	case err != nil:
		return nil, err
	}
	if d.PublicKey != nil && string(d.PublicKey) != string(e.PublicKey) {
		return nil, ErrKeyMismatch
	}
	if d.Status == DeviceRetired {
		return nil, ErrRetired
	}
	// A unit registered in inventory learns its board and software here; its
	// serial and model stay as inventory recorded them.
	if _, err := s.db.Exec(ctx,
		`UPDATE devices SET public_key = $2, enrolled_at = COALESCE(enrolled_at, now()),
		   board = CASE WHEN $3 = '' THEN board ELSE $3 END,
		   model = CASE WHEN model = '' THEN $3 ELSE model END,
		   timezone = CASE WHEN $4 = '' THEN timezone ELSE $4 END,
		   versions = $5, slot = $6, compatible = $7, capabilities = $8, sealing_key = $9
		 WHERE id = $1`,
		id, e.PublicKey, e.Board, e.Timezone, versions, e.Slot, e.Compatible, nonNilStrings(e.Capabilities), e.SealingKey); err != nil {
		return nil, err
	}
	d.PublicKey = e.PublicKey
	return d, nil
}

// Pairing is a code and a claim link an unclaimed screen shows.
type Pairing struct {
	Code      string // without its dash
	LinkToken string
	ExpiresAt time.Time
}

// IssuePairing gives an unclaimed device a new code and claim link,
// replacing any it had. Codes are limited to 20 an hour per device.
func (s *Store) IssuePairing(ctx context.Context, deviceID string) (*Pairing, error) {
	ok, _, err := s.Hit(ctx, "pair:"+deviceID, 20, time.Hour)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrPairingRateLimited
	}
	link, linkHash, err := auth.NewToken()
	if err != nil {
		return nil, err
	}
	for range 5 {
		code := devicewire.NewCode()
		var exp time.Time
		err := s.db.QueryRow(ctx,
			`WITH d AS (
			   UPDATE devices SET status = CASE WHEN status = 'unassigned' THEN 'pairing' ELSE status END
			    WHERE id = $1 AND status IN ('unassigned', 'pairing', 'shipped')
			   RETURNING id)
			 INSERT INTO device_pairing (device_id, code_hash, link_hash, expires_at)
			 SELECT id, $2, $3, now() + $4::interval FROM d
			 ON CONFLICT (device_id) DO UPDATE SET code_hash = EXCLUDED.code_hash, link_hash = EXCLUDED.link_hash,
			   issued_at = now(), expires_at = EXCLUDED.expires_at
			 RETURNING expires_at`,
			deviceID, auth.HashToken(code), linkHash, PairingTTL.String()).Scan(&exp)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return nil, ErrNotClaimable
		case isUniqueViolation(err):
			continue // another screen shows this code: draw again
		case err != nil:
			return nil, err
		}
		return &Pairing{Code: code, LinkToken: link, ExpiresAt: exp}, nil
	}
	return nil, errors.New("store: could not draw an unused pairing code")
}

// ClaimByCode claims the screen showing code (as typed: NormalizeCode
// forgives slips) into orgID.
func (s *Store) ClaimByCode(ctx context.Context, orgID, workspaceID, code, name string) (*Device, error) {
	code = devicewire.NormalizeCode(code)
	if code == "" {
		return nil, ErrNotFound
	}
	return s.claimPairing(ctx, `code_hash`, auth.HashToken(code), orgID, workspaceID, name)
}

// ClaimByLink claims the screen whose claim link carries token.
func (s *Store) ClaimByLink(ctx context.Context, orgID, workspaceID, token, name string) (*Device, error) {
	if token == "" {
		return nil, ErrNotFound
	}
	return s.claimPairing(ctx, `link_hash`, auth.HashToken(token), orgID, workspaceID, name)
}

func (s *Store) claimPairing(ctx context.Context, column, hash, orgID, workspaceID, name string) (*Device, error) {
	var out *Device
	err := s.InTx(ctx, func(tx *Store) error {
		var deviceID string
		err := tx.db.QueryRow(ctx,
			`SELECT device_id FROM device_pairing WHERE `+column+` = $1 AND expires_at > now()`,
			hash).Scan(&deviceID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		// The device's row, then its pairing: the order IssuePairing takes
		// them in when the screen reconnects meanwhile.
		if err := tx.lockDevice(ctx, deviceID); err != nil {
			return err
		}
		// It may have been given a new code, or been claimed, while we waited.
		err = tx.db.QueryRow(ctx,
			`SELECT device_id FROM device_pairing WHERE device_id = $1 AND `+column+` = $2 AND expires_at > now() FOR UPDATE`,
			deviceID, hash).Scan(&deviceID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		d, err := tx.claim(ctx, orgID, workspaceID, deviceID, name)
		if errors.Is(err, ErrNotClaimable) {
			// Shipped to another organization: to this caller, no such code.
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out = d
		return nil
	})
	return out, err
}

// claim binds deviceID to orgID, in the caller's transaction. A unit in
// inventory may be claimed by anyone; a shipped one only by the
// organization it was shipped to; a retired one never.
//
// It fails with a *LimitError when the organization has all the screens its
// plan allows.
func (s *Store) claim(ctx context.Context, orgID, workspaceID, deviceID, name string) (*Device, error) {
	// The device before the organization, as every claim path and
	// IssuePairing do: a code claim and an intent claim meeting on one
	// screen then wait for each other instead of deadlocking.
	if err := s.lockDevice(ctx, deviceID); err != nil {
		return nil, err
	}
	if err := s.checkDeviceRoom(ctx, orgID); err != nil {
		return nil, err
	}
	var ws *string
	if workspaceID != "" {
		var ok bool
		if err := s.db.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM workspaces WHERE id = $1 AND org_id = $2)`,
			workspaceID, orgID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrInvalidReference
		}
		ws = &workspaceID
	}
	var newName *string
	if name != "" {
		newName = &name
	}
	d, err := scanDevice(s.db.QueryRow(ctx,
		`UPDATE devices SET org_id = $1, workspace_id = $2, name = COALESCE($3::text, name),
		   status = $4, activated_at = now()
		 WHERE id = $5
		   AND ((org_id IS NULL AND status IN ('unassigned', 'pairing'))
		        OR (org_id = $1 AND status = 'shipped'))
		 RETURNING `+deviceColumns,
		orgID, ws, newName, DeviceActive, deviceID))
	if errors.Is(err, ErrNotFound) {
		return nil, ErrNotClaimable
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM device_pairing WHERE device_id = $1`, deviceID); err != nil {
		return nil, err
	}
	return d, nil
}

// lockDevice holds deviceID's row until the transaction ends. A screen's
// claim and its pairing are changed under this lock, taken first: IssuePairing
// takes it with its UPDATE of devices before it writes device_pairing, and the
// claims take it before device_pairing and the organization. A missing device
// is not an error here; the caller's own query finds that out.
func (s *Store) lockDevice(ctx context.Context, deviceID string) error {
	_, err := s.db.Exec(ctx, `SELECT 1 FROM devices WHERE id = $1 FOR NO KEY UPDATE`, deviceID)
	return err
}

// ── Claim intents ────────────────────────────────────────────────────

// Claim intent states.
const (
	IntentPending  = "pending"
	IntentClaimed  = "claimed"
	IntentExpired  = "expired"
	IntentRejected = "rejected"
)

// ClaimIntent is a phone's promise to claim whichever screen presents it.
type ClaimIntent struct {
	ID          string     `json:"id"`
	OrgID       string     `json:"org_id"`
	WorkspaceID string     `json:"workspace_id,omitempty"`
	Name        string     `json:"name"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
	UsedAt      *time.Time `json:"used_at,omitempty"`
	DeviceID    string     `json:"device_id,omitempty"`
	Rejected    string     `json:"rejected_reason,omitempty"`
}

// Status is the intent's state now.
func (c *ClaimIntent) Status(now time.Time) string {
	switch {
	case c.UsedAt != nil:
		return IntentClaimed
	case c.Rejected != "":
		return IntentRejected
	case !now.Before(c.ExpiresAt):
		return IntentExpired
	}
	return IntentPending
}

const intentColumns = `id, org_id, COALESCE(workspace_id, ''), name, created_at, expires_at, used_at,
	COALESCE(device_id, ''), COALESCE(rejected_reason, '')`

func scanIntent(row pgx.Row) (*ClaimIntent, error) {
	var c ClaimIntent
	err := row.Scan(&c.ID, &c.OrgID, &c.WorkspaceID, &c.Name, &c.CreatedAt, &c.ExpiresAt, &c.UsedAt, &c.DeviceID, &c.Rejected)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &c, err
}

// CreateClaimIntent mints an intent for orgID; the raw token goes to the
// phone and is never stored.
func (s *Store) CreateClaimIntent(ctx context.Context, orgID, workspaceID, name, createdBy string) (*ClaimIntent, string, error) {
	token, hash, err := auth.NewToken()
	if err != nil {
		return nil, "", err
	}
	var ws, by *string
	if workspaceID != "" {
		ws = &workspaceID
	}
	if createdBy != "" {
		by = &createdBy
	}
	var out *ClaimIntent
	err = s.inOrg(ctx, orgID, func(o *Store) error {
		c, err := scanIntent(o.db.QueryRow(ctx,
			`INSERT INTO claim_intents (org_id, id, token_hash, workspace_id, name, created_by, expires_at)
			 VALUES ($1, $2, $3, $4, $5, $6, now() + $7::interval)
			 RETURNING `+intentColumns,
			orgID, ids.New("cli"), hash, ws, name, by, ClaimIntentTTL.String()))
		if isForeignKeyViolation(err) {
			return ErrInvalidReference
		}
		out = c
		return err
	})
	return out, token, err
}

// ClaimIntentByID reads one of orgID's intents.
func (s *Store) ClaimIntentByID(ctx context.Context, orgID, id string) (*ClaimIntent, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) (*ClaimIntent, error) {
		return scanIntent(o.db.QueryRow(ctx, `SELECT `+intentColumns+` FROM claim_intents WHERE org_id = $1 AND id = $2`, orgID, id))
	})
}

// RedeemClaimIntent claims deviceID with the intent whose raw token a
// screen presented in hello. It returns the claimed device, or a
// devicewire.Reject* reason why not. Presenting the intent that already
// claimed this device again (a reconnect) succeeds.
func (s *Store) RedeemClaimIntent(ctx context.Context, deviceID, token string) (*Device, string, error) {
	var (
		out    *Device
		reason string
	)
	err := s.InTx(ctx, func(tx *Store) error {
		c, err := scanIntent(tx.db.QueryRow(ctx,
			`SELECT `+intentColumns+` FROM claim_intents WHERE token_hash = $1 FOR UPDATE`, auth.HashToken(token)))
		if errors.Is(err, ErrNotFound) {
			reason = devicewire.RejectInvalid
			return nil
		}
		if err != nil {
			return err
		}
		reject := func(r string) error {
			reason = r
			if r == devicewire.RejectExpired {
				return nil
			}
			_, err := tx.db.Exec(ctx, `UPDATE claim_intents SET rejected_reason = $3 WHERE org_id = $1 AND id = $2`, c.OrgID, c.ID, r)
			return err
		}
		switch c.Status(time.Now()) {
		case IntentClaimed:
			if c.DeviceID == deviceID {
				d, err := scanDevice(tx.db.QueryRow(ctx, `SELECT `+deviceColumns+` FROM devices WHERE id = $1 AND org_id = $2`, deviceID, c.OrgID))
				if err == nil {
					out = d
					return nil
				}
			}
			reason = devicewire.RejectUsed
			return nil
		case IntentRejected:
			reason = c.Rejected
			return nil
		case IntentExpired:
			return reject(devicewire.RejectExpired)
		}
		d, err := tx.claim(ctx, c.OrgID, c.WorkspaceID, deviceID, c.Name)
		switch {
		case errors.Is(err, ErrNotClaimable):
			var status string
			var org *string
			if err := tx.db.QueryRow(ctx, `SELECT status, org_id FROM devices WHERE id = $1`, deviceID).Scan(&status, &org); err != nil {
				return err
			}
			if status == DeviceRetired {
				return reject(devicewire.RejectInvalid)
			}
			return reject(devicewire.RejectWrongOrg)
		case errors.Is(err, ErrInvalidReference):
			return reject(devicewire.RejectInvalid)
		case isLimit(err):
			return reject(devicewire.RejectPlanLimit)
		case err != nil:
			return err
		}
		if _, err := tx.db.Exec(ctx,
			`UPDATE claim_intents SET used_at = now(), device_id = $3 WHERE org_id = $1 AND id = $2`,
			c.OrgID, c.ID, deviceID); err != nil {
			return err
		}
		out = d
		return nil
	})
	return out, reason, err
}

// ── Sessions ─────────────────────────────────────────────────────────

// Clone detection: a new session with another boot id taking over one that
// is still live is a strike; this many strikes within the window flag the
// device as cloned (two units sharing one key).
const (
	cloneStrikes = 3
	cloneWindow  = time.Hour
)

// SessionStart is what BeginSession found.
type SessionStart struct {
	Epoch int64
	// Strike: this session took over a live one from another boot.
	Strike bool
	// Suspected: that strike made the device suspected of being cloned
	// (for the first time).
	Suspected bool
}

// BeginSession records a new socket for deviceID from boot bootID: it bumps
// the session epoch and counts clone strikes.
func (s *Store) BeginSession(ctx context.Context, deviceID, bootID string) (*SessionStart, error) {
	var out SessionStart
	var suspectedBefore, suspectedAfter bool
	err := s.db.QueryRow(ctx,
		`WITH prev AS (
		   SELECT id, device_online(id) AND last_boot_id <> '' AND last_boot_id <> $2 AS strike,
		          clone_suspected_at IS NOT NULL AS suspected,
		          CASE WHEN clone_strike_at IS NULL OR clone_strike_at < now() - $3::interval THEN 0 ELSE clone_strikes END AS strikes
		     FROM devices WHERE id = $1 FOR UPDATE)
		 UPDATE devices d SET
		   session_epoch = d.session_epoch + 1,
		   last_boot_id  = $2,
		   last_seen     = now(),
		   clone_strikes = CASE WHEN prev.strike THEN prev.strikes + 1 ELSE prev.strikes END,
		   clone_strike_at = CASE WHEN prev.strike AND prev.strikes = 0 THEN now()
		                          WHEN prev.strikes = 0 THEN NULL ELSE d.clone_strike_at END,
		   clone_suspected_at = CASE WHEN prev.strike AND prev.strikes + 1 >= $4 AND d.clone_suspected_at IS NULL
		                             THEN now() ELSE d.clone_suspected_at END
		 FROM prev WHERE d.id = prev.id
		 RETURNING d.session_epoch, prev.strike, prev.suspected, d.clone_suspected_at IS NOT NULL`,
		deviceID, bootID, cloneWindow.String(), cloneStrikes).Scan(&out.Epoch, &out.Strike, &suspectedBefore, &suspectedAfter)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	out.Suspected = suspectedAfter && !suspectedBefore
	return &out, nil
}

// ClearCloneSuspicion is an operator's all-clear after checking the unit.
func (s *Store) ClearCloneSuspicion(ctx context.Context, deviceID string) error {
	_, err := s.db.Exec(ctx,
		`UPDATE devices SET clone_suspected_at = NULL, clone_strikes = 0, clone_strike_at = NULL WHERE id = $1`, deviceID)
	return err
}

// TouchDevice records that a device was seen now.
func (s *Store) TouchDevice(ctx context.Context, deviceID string) error {
	_, err := s.db.Exec(ctx, `UPDATE devices SET last_seen = now() WHERE id = $1`, deviceID)
	return err
}

// TouchLastSeen stamps last_seen at most every five minutes: presence comes
// from device_sessions, so this only records when a device was last around.
func (s *Store) TouchLastSeen(ctx context.Context, deviceID string) error {
	_, err := s.db.Exec(ctx,
		`UPDATE devices SET last_seen = now()
		  WHERE id = $1 AND (last_seen IS NULL OR last_seen < now() - interval '5 minutes')`, deviceID)
	return err
}

// MergeTelemetry merges fields into the device's telemetry under key
// ("status", "metrics", "ota"), and stamps last_seen.
func (s *Store) MergeTelemetry(ctx context.Context, deviceID, key string, value any) error {
	b, err := jsonOrEmpty(value)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx,
		`UPDATE devices SET telemetry = telemetry || jsonb_build_object($2::text, $3::jsonb), last_seen = now()
		  WHERE id = $1`, deviceID, key, b)
	return err
}

// DeviceTimezone is the timezone a device reported (IANA), or "".
func (s *Store) DeviceTimezone(ctx context.Context, deviceID string) (string, error) {
	var tz string
	err := s.db.QueryRow(ctx, `SELECT timezone FROM devices WHERE id = $1`, deviceID).Scan(&tz)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return tz, err
}

// RecordManifest records the etag of the manifest just built for a device
// and returns its version: bumped when the etag changed, so a device that
// already applied this program is not told again.
func (s *Store) RecordManifest(ctx context.Context, deviceID, etag string) (version int64, changed bool, err error) {
	err = s.db.QueryRow(ctx,
		`WITH old AS (SELECT id, manifest_etag FROM devices WHERE id = $1 FOR UPDATE)
		 UPDATE devices d SET
		   manifest_version = CASE WHEN old.manifest_etag = $2 THEN d.manifest_version ELSE d.manifest_version + 1 END,
		   manifest_changed_at = CASE WHEN old.manifest_etag = $2 THEN d.manifest_changed_at ELSE now() END,
		   manifest_etag = $2
		  FROM old WHERE d.id = old.id
		 RETURNING d.manifest_version, old.manifest_etag <> $2`, deviceID, etag).Scan(&version, &changed)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, ErrNotFound
	}
	return version, changed, err
}

// RecordManifestApplied records what a device made of a manifest version.
// When that is the current version, fully applied for the first time, it
// also returns how long ago it changed (ok false otherwise).
func (s *Store) RecordManifestApplied(ctx context.Context, deviceID string, version int64, status string) (lag time.Duration, ok bool, err error) {
	var secs *float64
	err = s.db.QueryRow(ctx,
		`WITH old AS (SELECT id, applied_manifest_version AS applied FROM devices WHERE id = $1 FOR UPDATE)
		 UPDATE devices d SET applied_manifest_version = $2, manifest_status = $3
		   FROM old WHERE d.id = old.id
		 RETURNING CASE WHEN $3 = 'applied' AND $2 = d.manifest_version AND old.applied < $2
		                THEN extract(epoch FROM now() - d.manifest_changed_at)::float8 END`,
		deviceID, version, status).Scan(&secs)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil || secs == nil {
		return 0, false, err
	}
	return time.Duration(max(*secs, 0) * float64(time.Second)), true, nil
}

// RestartManifestClock starts a device's propagation clock again when it
// reconnects behind: the time it spent offline isn't the fleet's delay.
func (s *Store) RestartManifestClock(ctx context.Context, deviceID string) error {
	_, err := s.db.Exec(ctx,
		`UPDATE devices SET manifest_changed_at = now()
		  WHERE id = $1 AND applied_manifest_version < manifest_version`, deviceID)
	return err
}

func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

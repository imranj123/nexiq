package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/ids"
)

// Release channels.
const (
	ChannelDev    = "dev"
	ChannelBeta   = "beta"
	ChannelStable = "stable"
)

// Release statuses.
const (
	ReleaseUploading = "uploading"
	ReleaseVerifying = "verifying"
	ReleaseReady     = "ready"
	ReleaseFailed    = "failed"
	ReleaseYanked    = "yanked"
)

// Rollout statuses.
const (
	RolloutRunning   = "running"
	RolloutPaused    = "paused"
	RolloutHalted    = "halted"
	RolloutCompleted = "completed"
	RolloutCancelled = "cancelled"
)

// ErrRolloutActive: the board family and channel already have a running or
// paused rollout.
var ErrRolloutActive = errors.New("store: a rollout is already active for that board family and channel")

// ErrReleaseExists: a release of that version exists for the board family.
var ErrReleaseExists = errors.New("store: that version exists for that board family")

// Release is one signed update bundle.
type Release struct {
	RescueApprovedAt *time.Time `json:"rescue_approved_at,omitempty"`
	ID               string     `json:"id"`
	Version          string     `json:"version"`
	Compatible       string     `json:"compatible"`
	Channel          string     `json:"channel"`
	Status           string     `json:"status"`
	BundleKey        string     `json:"-"`
	UploadID         string     `json:"-"`
	SHA256           string     `json:"sha256,omitempty"`
	Size             int64      `json:"size,omitempty"`
	DeclaredSize     int64      `json:"declared_size"`
	Notes            string     `json:"notes"`
	Error            string     `json:"error,omitempty"`
	CreatedBy        string     `json:"created_by,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	ReadyAt          *time.Time `json:"ready_at,omitempty"`
	YankedAt         *time.Time `json:"yanked_at,omitempty"`
}

const releaseColumns = `id, version, compatible, channel, status, bundle_key, COALESCE(upload_id, ''),
	COALESCE(sha256, ''), COALESCE(size, 0), declared_size, notes, COALESCE(error, ''), COALESCE(created_by, ''),
	created_at, ready_at, yanked_at, rescue_approved_at`

func scanRelease(row rowScanner) (*Release, error) {
	r := &Release{}
	err := row.Scan(&r.ID, &r.Version, &r.Compatible, &r.Channel, &r.Status, &r.BundleKey, &r.UploadID, &r.SHA256,
		&r.Size, &r.DeclaredSize, &r.Notes, &r.Error, &r.CreatedBy, &r.CreatedAt, &r.ReadyAt, &r.YankedAt, &r.RescueApprovedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

// NewRelease describes a release whose bundle is about to be uploaded.
type NewRelease struct {
	Version, Compatible, Channel, Notes, CreatedBy string
	DeclaredSize                                   int64
	// BundleKey and UploadID are where the bundle is being uploaded.
	BundleKey, UploadID string
}

// CreateRelease records a release in uploading.
func (s *Store) CreateRelease(ctx context.Context, n NewRelease) (*Release, error) {
	r, err := scanRelease(s.db.QueryRow(ctx,
		`INSERT INTO os_releases (id, version, compatible, channel, bundle_key, upload_id, declared_size, notes, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING `+releaseColumns,
		ids.New("rel"), n.Version, n.Compatible, n.Channel, n.BundleKey, nullable(n.UploadID), n.DeclaredSize, n.Notes,
		nullable(n.CreatedBy)))
	if isUniqueViolation(err) {
		return nil, ErrReleaseExists
	}
	return r, err
}

// ReleaseByID returns one release.
func (s *Store) ReleaseByID(ctx context.Context, id string) (*Release, error) {
	return scanRelease(s.db.QueryRow(ctx, `SELECT `+releaseColumns+` FROM os_releases WHERE id = $1`, id))
}

// Releases lists releases, newest first; compatible and channel narrow it.
func (s *Store) Releases(ctx context.Context, compatible, channel string) ([]*Release, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+releaseColumns+` FROM os_releases
		 WHERE ($1 = '' OR compatible = $1) AND ($2 = '' OR channel = $2)
		 ORDER BY created_at DESC LIMIT 200`, compatible, channel)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Release, error) { return scanRelease(r) })
}

// MarkReleaseVerifying records that the bundle is uploaded and being read.
func (s *Store) MarkReleaseVerifying(ctx context.Context, id string) (*Release, error) {
	return scanRelease(s.db.QueryRow(ctx,
		`UPDATE os_releases SET status = 'verifying', upload_id = NULL WHERE id = $1 AND status IN ('uploading', 'verifying')
		 RETURNING `+releaseColumns, id))
}

// MarkReleaseReady records the bundle's checksum and size, as read back.
func (s *Store) MarkReleaseReady(ctx context.Context, id, sha256 string, size int64) (*Release, error) {
	return scanRelease(s.db.QueryRow(ctx,
		`UPDATE os_releases SET status = 'ready', sha256 = $2, size = $3, error = NULL, ready_at = now()
		 WHERE id = $1 AND status = 'verifying' RETURNING `+releaseColumns, id, sha256, size))
}

// MarkReleaseFailed records why a bundle was refused.
func (s *Store) MarkReleaseFailed(ctx context.Context, id, reason string) (*Release, error) {
	return scanRelease(s.db.QueryRow(ctx,
		`UPDATE os_releases SET status = 'failed', error = $2, upload_id = NULL
		 WHERE id = $1 AND status IN ('uploading', 'verifying') RETURNING `+releaseColumns, id, reason))
}

// YankRelease withdraws a release: no new offer is made for it, and its
// rollouts are cancelled by the caller.
func (s *Store) YankRelease(ctx context.Context, id string) (*Release, error) {
	return scanRelease(s.db.QueryRow(ctx,
		`UPDATE os_releases SET status = 'yanked', yanked_at = now() WHERE id = $1 AND status = 'ready'
		 RETURNING `+releaseColumns, id))
}

// StaleReleaseUploads lists releases still uploading after cutoff, for the
// sweep to abort.
func (s *Store) StaleReleaseUploads(ctx context.Context, cutoff time.Time) ([]*Release, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+releaseColumns+` FROM os_releases WHERE status = 'uploading' AND created_at < $1`, cutoff)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Release, error) { return scanRelease(r) })
}

// ── Rollouts ─────────────────────────────────────────────────────────

// Rollout offers a release to a channel in stages.
type Rollout struct {
	ID              string     `json:"id"`
	ReleaseID       string     `json:"release_id"`
	Compatible      string     `json:"compatible"`
	Channel         string     `json:"channel"`
	Status          string     `json:"status"`
	Stages          []int32    `json:"stages"`
	Stage           int        `json:"stage"`
	StageStartedAt  time.Time  `json:"stage_started_at"`
	SoakSeconds     int        `json:"soak_seconds"`
	MaxFailureRate  float32    `json:"max_failure_rate"`
	MaxRollbackRate float32    `json:"max_rollback_rate"`
	MinSample       int        `json:"min_sample"`
	Mandatory       bool       `json:"mandatory"`
	WindowStart     string     `json:"window_start,omitempty"`
	WindowEnd       string     `json:"window_end,omitempty"`
	HaltedReason    string     `json:"halted_reason,omitempty"`
	CreatedBy       string     `json:"created_by,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
}

// Percent is the share of eligible screens the current stage reaches.
func (r *Rollout) Percent() int {
	if len(r.Stages) == 0 {
		return 100
	}
	i := min(r.Stage, len(r.Stages)-1)
	return int(r.Stages[i])
}

// LastStage reports whether the rollout is at its final stage.
func (r *Rollout) LastStage() bool { return r.Stage >= len(r.Stages)-1 }

const rolloutColumns = `id, release_id, compatible, channel, status, stages, stage, stage_started_at, soak_seconds,
	max_failure_rate, max_rollback_rate, min_sample, mandatory, COALESCE(window_start, ''), COALESCE(window_end, ''),
	COALESCE(halted_reason, ''), COALESCE(created_by, ''), created_at, updated_at, finished_at`

func scanRollout(row rowScanner) (*Rollout, error) {
	r := &Rollout{}
	err := row.Scan(&r.ID, &r.ReleaseID, &r.Compatible, &r.Channel, &r.Status, &r.Stages, &r.Stage, &r.StageStartedAt,
		&r.SoakSeconds, &r.MaxFailureRate, &r.MaxRollbackRate, &r.MinSample, &r.Mandatory, &r.WindowStart, &r.WindowEnd,
		&r.HaltedReason, &r.CreatedBy, &r.CreatedAt, &r.UpdatedAt, &r.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

// NewRollout describes a rollout to start.
type NewRollout struct {
	ReleaseID                       string
	Stages                          []int32
	SoakSeconds                     int
	MaxFailureRate, MaxRollbackRate float32
	MinSample                       int
	Mandatory                       bool
	WindowStart, WindowEnd          string
	CreatedBy                       string
}

// CreateRollout starts a rollout of a ready release on its channel. It
// fails with ErrRolloutActive while another is running or paused there, and
// ErrNotFound for a release that is not ready.
func (s *Store) CreateRollout(ctx context.Context, n NewRollout) (*Rollout, error) {
	if len(n.Stages) == 0 {
		n.Stages = []int32{1, 10, 50, 100}
	}
	if n.MinSample < 1 {
		n.MinSample = 5
	}
	var r *Rollout
	err := s.InTx(ctx, func(tx *Store) error {
		// A rollout that reached its last stage and soaked there is done:
		// the new one replaces it.
		if _, err := tx.db.Exec(ctx,
			`UPDATE ota_rollouts o SET status = 'completed', finished_at = now(), updated_at = now()
			   FROM os_releases rel
			  WHERE rel.id = $1 AND o.compatible = rel.compatible AND o.channel = rel.channel
			    AND o.status IN ('running', 'paused') AND o.stage >= cardinality(o.stages) - 1
			    AND o.stage_started_at + make_interval(secs => o.soak_seconds) <= now()`, n.ReleaseID); err != nil {
			return err
		}
		var err error
		r, err = tx.insertRollout(ctx, n)
		return err
	})
	return r, err
}

func (s *Store) insertRollout(ctx context.Context, n NewRollout) (*Rollout, error) {
	r, err := scanRollout(s.db.QueryRow(ctx,
		`INSERT INTO ota_rollouts (id, release_id, compatible, channel, stages, soak_seconds, max_failure_rate,
		                           max_rollback_rate, min_sample, mandatory, window_start, window_end, created_by)
		 SELECT $1, r.id, r.compatible, r.channel, $3, $4, $5, $6, $7, $8, $9, $10, $11
		   FROM os_releases r WHERE r.id = $2 AND r.status = 'ready'
		 RETURNING `+rolloutColumns,
		ids.New("rol"), n.ReleaseID, n.Stages, n.SoakSeconds, n.MaxFailureRate, n.MaxRollbackRate, n.MinSample,
		n.Mandatory, nullable(n.WindowStart), nullable(n.WindowEnd), nullable(n.CreatedBy)))
	if isUniqueViolation(err) {
		return nil, ErrRolloutActive
	}
	return r, err
}

// RolloutByID returns one rollout.
func (s *Store) RolloutByID(ctx context.Context, id string) (*Rollout, error) {
	return scanRollout(s.db.QueryRow(ctx, `SELECT `+rolloutColumns+` FROM ota_rollouts WHERE id = $1`, id))
}

// Rollouts lists rollouts, newest first; active only when asked.
func (s *Store) Rollouts(ctx context.Context, activeOnly bool) ([]*Rollout, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+rolloutColumns+` FROM ota_rollouts
		 WHERE NOT $1 OR status IN ('running', 'paused') ORDER BY created_at DESC LIMIT 200`, activeOnly)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Rollout, error) { return scanRollout(r) })
}

// RunningRollouts lists the rollouts the engine works on.
func (s *Store) RunningRollouts(ctx context.Context) ([]*Rollout, error) {
	rows, err := s.db.Query(ctx, `SELECT `+rolloutColumns+` FROM ota_rollouts WHERE status = 'running' ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Rollout, error) { return scanRollout(r) })
}

// SetRolloutStatus moves a rollout between statuses: from each of from to
// status. A halt records its reason; a finished status its time.
// ErrNotFound when it is in none of from.
func (s *Store) SetRolloutStatus(ctx context.Context, id, status, reason string, from ...string) (*Rollout, error) {
	return scanRollout(s.db.QueryRow(ctx,
		`UPDATE ota_rollouts SET status = $2, halted_reason = NULLIF($3, ''), updated_at = now(),
		   finished_at = CASE WHEN $2 IN ('halted', 'completed', 'cancelled') THEN now() END,
		   stage_started_at = CASE WHEN status = 'paused' AND $2 = 'running' THEN now() ELSE stage_started_at END
		 WHERE id = $1 AND status = ANY($4) RETURNING `+rolloutColumns, id, status, reason, from))
}

// AdvanceRollout moves a running rollout to its next stage.
func (s *Store) AdvanceRollout(ctx context.Context, id string, stage int) (*Rollout, error) {
	return scanRollout(s.db.QueryRow(ctx,
		`UPDATE ota_rollouts SET stage = $2, stage_started_at = now(), updated_at = now()
		 WHERE id = $1 AND status = 'running' AND stage = $2 - 1 RETURNING `+rolloutColumns, id, stage))
}

// ── Eligibility and attempts ─────────────────────────────────────────

// OTACandidate is a screen a rollout might offer its release to.
type OTACandidate struct {
	DeviceID  string
	OrgID     string
	OSVersion string
	// WindowStart and WindowEnd are the organization's install window.
	WindowStart, WindowEnd string
}

// OTACandidates lists the screens that could take a rollout's release now:
// connected, of its board family and able to update, not yet offered it by
// this rollout and with no update in progress, in inventory or in an
// organization that follows the channel and updates automatically (or any
// organization, for a mandatory rollout). Whether a screen's version is
// older, and whether it falls in the stage's cohort, the caller decides.
func (s *Store) OTACandidates(ctx context.Context, r *Rollout) ([]OTACandidate, error) {
	rows, err := s.db.Query(ctx,
		`SELECT d.id, COALESCE(d.org_id, ''), COALESCE(d.versions->>'os', ''),
		        COALESCE(o.update_window_start, ''), COALESCE(o.update_window_end, '')
		   FROM devices d LEFT JOIN organizations o ON o.id = d.org_id
		  WHERE d.compatible = $1 AND d.status <> 'retired' AND device_online(d.id)
		    AND 'ota' = ANY(d.capabilities)
		    AND (d.org_id IS NULL AND $2 = 'stable'
		         OR (o.deleted_at IS NULL AND (o.auto_update OR $3)
		             AND ($2 = 'stable' OR ($2 = 'beta' AND o.update_channel IN ('beta', 'dev'))
		                  OR ($2 = 'dev' AND o.update_channel = 'dev'))))
		    AND NOT EXISTS (SELECT 1 FROM ota_attempts a WHERE a.device_id = d.id
		                      AND (a.rollout_id = $4 OR a.finished_at IS NULL))`,
		r.Compatible, r.Channel, r.Mandatory, r.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (OTACandidate, error) {
		var c OTACandidate
		err := row.Scan(&c.DeviceID, &c.OrgID, &c.OSVersion, &c.WindowStart, &c.WindowEnd)
		return c, err
	})
}

// Attempt is one screen's run through an update offer.
type Attempt struct {
	Rescue      bool       `json:"rescue"`
	OfferID     string     `json:"offer_id"`
	RolloutID   string     `json:"rollout_id,omitempty"`
	ReleaseID   string     `json:"release_id"`
	DeviceID    string     `json:"device_id"`
	OrgID       string     `json:"org_id,omitempty"`
	FromVersion string     `json:"from_version,omitempty"`
	Phase       string     `json:"phase"`
	Progress    *float32   `json:"progress,omitempty"`
	Slot        string     `json:"slot,omitempty"`
	ErrorCode   string     `json:"error_code,omitempty"`
	Error       string     `json:"error,omitempty"` // why it failed, in the screen's words
	RequestedBy string     `json:"requested_by,omitempty"`
	OfferedAt   time.Time  `json:"offered_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
}

// Finished reports whether the attempt has ended.
func (a *Attempt) Finished() bool { return a.FinishedAt != nil }

const attemptColumns = `offer_id, COALESCE(rollout_id, ''), release_id, device_id, COALESCE(org_id, ''), from_version,
	phase, progress, COALESCE(slot, ''), COALESCE(error_code, ''), COALESCE(requested_by, ''), offered_at, updated_at,
	finished_at, COALESCE(error, ''), rescue`

func scanAttempt(row rowScanner) (*Attempt, error) {
	a := &Attempt{}
	err := row.Scan(&a.OfferID, &a.RolloutID, &a.ReleaseID, &a.DeviceID, &a.OrgID, &a.FromVersion, &a.Phase, &a.Progress,
		&a.Slot, &a.ErrorCode, &a.RequestedBy, &a.OfferedAt, &a.UpdatedAt, &a.FinishedAt, &a.Error, &a.Rescue)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

// ErrUpdateInProgress: the screen already has an update under way.
var ErrUpdateInProgress = errors.New("store: an update is already in progress on that screen")

// CreateAttempt records an offer to a screen. A screen has one open attempt
// at a time: ErrUpdateInProgress otherwise.
func (s *Store) CreateAttempt(ctx context.Context, a Attempt) (*Attempt, error) {
	if a.OfferID == "" {
		a.OfferID = ids.New("ota")
	}
	var out *Attempt
	err := s.InTx(ctx, func(tx *Store) error {
		// Serialise offers to one screen.
		if _, err := tx.db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('ota:' || $1))`, a.DeviceID); err != nil {
			return err
		}
		var open bool
		if err := tx.db.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM ota_attempts WHERE device_id = $1 AND finished_at IS NULL)`, a.DeviceID,
		).Scan(&open); err != nil {
			return err
		}
		if open {
			return ErrUpdateInProgress
		}
		var err error
		out, err = scanAttempt(tx.db.QueryRow(ctx,
			`INSERT INTO ota_attempts (offer_id, rollout_id, release_id, device_id, org_id, from_version, requested_by)
			 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+attemptColumns,
			a.OfferID, nullable(a.RolloutID), a.ReleaseID, a.DeviceID, nullable(a.OrgID), a.FromVersion,
			nullable(a.RequestedBy)))
		if isUniqueViolation(err) {
			return ErrUpdateInProgress
		}
		return err
	})
	return out, err
}

// AttemptByOffer returns one attempt.
func (s *Store) AttemptByOffer(ctx context.Context, offerID string) (*Attempt, error) {
	return scanAttempt(s.db.QueryRow(ctx, `SELECT `+attemptColumns+` FROM ota_attempts WHERE offer_id = $1`, offerID))
}

// terminalPhases end an attempt.
var terminalPhases = []string{"succeeded", "failed", "rolled_back", "cancelled"}

// OTAReport is what a screen says about an offer.
type OTAReport struct {
	OfferID, Phase, Slot, ErrorCode string
	// Error is why it failed, in the screen's words (at most 300 characters).
	Error    string
	Progress *float32
}

// ApplyOTAState records a screen's report about one of its offers. A
// finished attempt changes no more, except that a success the screen later
// undoes (it rolled back after reporting) becomes rolled_back. It returns
// the attempt, and ErrNotFound for an offer that is not this screen's.
func (s *Store) ApplyOTAState(ctx context.Context, deviceID string, r OTAReport) (*Attempt, error) {
	return scanAttempt(s.db.QueryRow(ctx,
		`UPDATE ota_attempts SET phase = $3, progress = $4, slot = NULLIF($5, ''), error_code = NULLIF($6, ''),
		   error = NULLIF(left($8, 300), ''), updated_at = now(), finished_at = CASE WHEN $3 = ANY($7) THEN COALESCE(finished_at, now()) END
		 WHERE offer_id = $2 AND device_id = $1
		   AND (finished_at IS NULL OR (phase = 'succeeded' AND $3 = 'rolled_back'))
		 RETURNING `+attemptColumns,
		deviceID, r.OfferID, r.Phase, r.Progress, r.Slot, r.ErrorCode, terminalPhases, r.Error))
}

// CancelAttempt ends an open attempt as cancelled (the offer was withdrawn),
// returning it; ErrNotFound when it had already ended.
func (s *Store) CancelAttempt(ctx context.Context, offerID string) (*Attempt, error) {
	return scanAttempt(s.db.QueryRow(ctx,
		`UPDATE ota_attempts SET phase = 'cancelled', updated_at = now(), finished_at = now()
		 WHERE offer_id = $1 AND finished_at IS NULL RETURNING `+attemptColumns, offerID))
}

// OpenAttempts lists a rollout's attempts that have not ended.
func (s *Store) OpenAttempts(ctx context.Context, rolloutID string) ([]*Attempt, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+attemptColumns+` FROM ota_attempts WHERE rollout_id = $1 AND finished_at IS NULL`, rolloutID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Attempt, error) { return scanAttempt(r) })
}

// ExpireSilentAttempts ends attempts a screen stopped reporting on. An
// offer never taken up is withdrawn (cancelled, not a failure); a screen
// that went quiet while installing, rebooting or confirming failed (it may
// be stuck: that is what halts a rollout); one waiting for its install
// window is given longer.
func (s *Store) ExpireSilentAttempts(ctx context.Context, now time.Time, offer, install, deferred time.Duration) (int64, error) {
	tag, err := s.db.Exec(ctx,
		`UPDATE ota_attempts SET
		   phase = CASE WHEN phase IN ('installing', 'reboot_pending', 'confirming') THEN 'failed' ELSE 'cancelled' END,
		   error_code = CASE WHEN phase IN ('installing', 'reboot_pending', 'confirming') THEN 'timeout' ELSE 'no_response' END,
		   updated_at = $1::timestamptz, finished_at = $1::timestamptz
		 WHERE finished_at IS NULL AND (
		       (phase IN ('installing', 'reboot_pending', 'confirming') AND updated_at < $1::timestamptz - make_interval(secs => $3))
		    OR (phase = 'deferred' AND updated_at < $1::timestamptz - make_interval(secs => $4))
		    OR (phase IN ('offered', 'downloading', 'verifying') AND updated_at < $1::timestamptz - make_interval(secs => $2)))`,
		now, offer.Seconds(), install.Seconds(), deferred.Seconds())
	return tag.RowsAffected(), err
}

// DeleteAttempt forgets an offer that never left (the screen went offline
// before it was sent).
func (s *Store) DeleteAttempt(ctx context.Context, offerID string) (bool, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM ota_attempts WHERE offer_id = $1 AND phase = 'offered'`, offerID)
	return tag.RowsAffected() == 1, err
}

// RolloutCounts are a rollout's attempts by outcome.
type RolloutCounts struct {
	Offered    int `json:"offered"`
	InProgress int `json:"in_progress"`
	Succeeded  int `json:"succeeded"`
	Failed     int `json:"failed"`
	RolledBack int `json:"rolled_back"`
	Cancelled  int `json:"cancelled"`
	Deferred   int `json:"deferred"`
}

// Finished is how many attempts ended in success, failure or rollback: the
// sample the halt rule looks at.
func (c RolloutCounts) Finished() int { return c.Succeeded + c.Failed + c.RolledBack }

// RolloutCountsOf counts a rollout's attempts.
func (s *Store) RolloutCountsOf(ctx context.Context, rolloutID string) (RolloutCounts, error) {
	var c RolloutCounts
	err := s.db.QueryRow(ctx,
		`SELECT count(*),
		        count(*) FILTER (WHERE finished_at IS NULL AND phase <> 'deferred'),
		        count(*) FILTER (WHERE phase = 'succeeded'),
		        count(*) FILTER (WHERE phase = 'failed'),
		        count(*) FILTER (WHERE phase = 'rolled_back'),
		        count(*) FILTER (WHERE phase = 'cancelled'),
		        count(*) FILTER (WHERE phase = 'deferred')
		   FROM ota_attempts WHERE rollout_id = $1`, rolloutID,
	).Scan(&c.Offered, &c.InProgress, &c.Succeeded, &c.Failed, &c.RolledBack, &c.Cancelled, &c.Deferred)
	return c, err
}

// DeviceAttempts is a screen's update history, newest first. A non-empty
// orgID restricts it to the organization's own attempts.
func (s *Store) DeviceAttempts(ctx context.Context, orgID, deviceID string, limit int) ([]*Attempt, error) {
	query := func(o *Store) ([]*Attempt, error) {
		rows, err := o.db.Query(ctx,
			`SELECT `+attemptColumns+` FROM ota_attempts WHERE device_id = $1 AND ($2 = '' OR org_id = $2)
			 ORDER BY offered_at DESC LIMIT $3`, deviceID, orgID, limit)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Attempt, error) { return scanAttempt(r) })
	}
	if orgID == "" {
		return query(s)
	}
	return orgScoped(ctx, s, orgID, query)
}

// ── An organization's update policy ──────────────────────────────────

// UpdatePolicy is how an organization's screens take updates.
type UpdatePolicy struct {
	Channel     string `json:"channel"`
	AutoUpdate  bool   `json:"auto_update"`
	WindowStart string `json:"window_start,omitempty"`
	WindowEnd   string `json:"window_end,omitempty"`
}

// UpdatePolicyOf returns an organization's update policy.
func (s *Store) UpdatePolicyOf(ctx context.Context, orgID string) (UpdatePolicy, error) {
	var p UpdatePolicy
	err := s.db.QueryRow(ctx,
		`SELECT update_channel, auto_update, COALESCE(update_window_start, ''), COALESCE(update_window_end, '')
		   FROM organizations WHERE id = $1`, orgID).Scan(&p.Channel, &p.AutoUpdate, &p.WindowStart, &p.WindowEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// SetUpdatePolicy changes an organization's update policy.
func (s *Store) SetUpdatePolicy(ctx context.Context, orgID string, p UpdatePolicy) (UpdatePolicy, error) {
	_, err := s.db.Exec(ctx,
		`UPDATE organizations SET update_channel = $2, auto_update = $3, update_window_start = NULLIF($4, ''),
		   update_window_end = NULLIF($5, ''), updated_at = now() WHERE id = $1`,
		orgID, p.Channel, p.AutoUpdate, p.WindowStart, p.WindowEnd)
	if err != nil {
		return p, err
	}
	return s.UpdatePolicyOf(ctx, orgID)
}

// LatestRelease is the newest ready release for a board family on a
// channel (or a more conservative one: beta screens take stable releases
// too, dev screens both).
func (s *Store) LatestRelease(ctx context.Context, compatible, channel string) (*Release, error) {
	channels := map[string][]string{
		ChannelStable: {ChannelStable},
		ChannelBeta:   {ChannelBeta, ChannelStable},
		ChannelDev:    {ChannelDev, ChannelBeta, ChannelStable},
	}[channel]
	return scanRelease(s.db.QueryRow(ctx,
		`SELECT `+releaseColumns+` FROM os_releases
		 WHERE compatible = $1 AND channel = ANY($2) AND status = 'ready'
		 ORDER BY ready_at DESC LIMIT 1`, compatible, channels))
}

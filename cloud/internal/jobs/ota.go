package jobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/ota"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

const queueOTA = "ota"

// OTA timing.
const (
	// otaTickEvery is how often running rollouts are looked at.
	otaTickEvery = time.Minute
	// offersPerTick bounds how many screens one rollout offers to a minute,
	// so a 100% stage does not ring every screen at once.
	offersPerTick = 250
	// An offer nobody answered is withdrawn after this; a screen that went
	// silent while installing or rebooting counts as failed after
	// installSilence (it may be stuck, which is what halts a rollout).
	offerSilence   = 6 * time.Hour
	installSilence = 2 * time.Hour
	// deferredSilence: a screen waiting for its install window reports
	// again when the window opens.
	deferredSilence = 48 * time.Hour
	// ReleaseUploadTTL is how long a release bundle may take to upload.
	ReleaseUploadTTL = 24 * time.Hour
)

// OTATickArgs is the periodic rollout engine.
type OTATickArgs struct{}

// Kind implements river.JobArgs.
func (OTATickArgs) Kind() string { return "ota_tick" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (OTATickArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: queueOTA, MaxAttempts: 1}
}

// VerifyReleaseArgs reads an uploaded bundle back: its checksum and size.
type VerifyReleaseArgs struct {
	ReleaseID string `json:"release_id"`
}

// Kind implements river.JobArgs.
func (VerifyReleaseArgs) Kind() string { return "ota_verify_release" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (VerifyReleaseArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: queueOTA, MaxAttempts: 5}
}

// VerifyRelease schedules reading a release's uploaded bundle, in tx.
func (q *Queue) VerifyRelease(ctx context.Context, tx *store.Store, releaseID string) error {
	return q.insert(ctx, tx, VerifyReleaseArgs{ReleaseID: releaseID})
}

// DeviceSender queues a message for a device (devicebus.Bus).
type DeviceSender interface {
	Send(ctx context.Context, deviceID, typ string, payload any) error
}

// OTA runs rollouts: it offers releases to screens stage by stage, halts
// a rollout whose failures or rollbacks pass its thresholds and withdraws
// its open offers, and completes one that has soaked at 100%.
type OTA struct {
	Store   *store.Store
	Devices DeviceSender
	Objects *storage.Store
	Log     *slog.Logger
	// Now is the clock, for tests; nil is time.Now.
	Now func() time.Time
}

func (o *OTA) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

// Offer builds the offer message for an attempt.
func Offer(a *store.Attempt, rel *store.Release, mandatory bool, windowStart, windowEnd string) devicewire.OtaOffer {
	authorization := "fleet_policy"
	if a.RequestedBy != "" && a.RolloutID == "" {
		authorization = "management"
	}
	offer := devicewire.OtaOffer{
		OfferID: a.OfferID, Version: rel.Version, Channel: rel.Channel, Compatible: rel.Compatible,
		Bundle: devicewire.Bundle{SHA256: rel.SHA256, Size: rel.Size}, Mandatory: mandatory,
		Authorization: authorization,
	}
	if windowStart != "" && windowEnd != "" {
		offer.Window = &devicewire.Window{Start: windowStart, End: windowEnd}
	}
	return offer
}

// Tick works every running rollout once.
func (o *OTA) Tick(ctx context.Context) error {
	if n, err := o.expire(ctx); err != nil {
		return err
	} else if n > 0 {
		o.Log.InfoContext(ctx, "ota attempts expired", "count", n)
	}
	if err := o.abortStaleUploads(ctx); err != nil {
		return err
	}
	// A fleet-wide freeze stops every rollout where it stands: no stage
	// advances and no screen is offered anything until it is lifted.
	if frozen, err := o.Store.OTAFrozen(ctx); err != nil || frozen != nil {
		return err
	}
	rollouts, err := o.Store.RunningRollouts(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range rollouts {
		if err := o.work(ctx, r); err != nil {
			errs = append(errs, fmt.Errorf("rollout %s: %w", r.ID, err))
		}
	}
	return errors.Join(errs...)
}

// abortStaleUploads gives up on release bundles nobody finished uploading.
func (o *OTA) abortStaleUploads(ctx context.Context) error {
	stale, err := o.Store.StaleReleaseUploads(ctx, o.now().Add(-ReleaseUploadTTL))
	if err != nil {
		return err
	}
	for _, rel := range stale {
		if o.Objects != nil && rel.UploadID != "" {
			if err := o.Objects.AbortMultipart(ctx, rel.BundleKey, rel.UploadID); err != nil {
				o.Log.WarnContext(ctx, "abort release upload", "release_id", rel.ID, "err", err)
			}
		}
		if _, err := o.Store.MarkReleaseFailed(ctx, rel.ID, "the upload was not finished within a day"); err != nil &&
			!errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	return nil
}

// expire ends attempts screens went quiet on.
func (o *OTA) expire(ctx context.Context) (int64, error) {
	return o.Store.ExpireSilentAttempts(ctx, o.now(), offerSilence, installSilence, deferredSilence)
}

func (o *OTA) work(ctx context.Context, r *store.Rollout) error {
	rel, err := o.Store.ReleaseByID(ctx, r.ReleaseID)
	if err != nil {
		return err
	}
	if rel.Status != store.ReleaseReady {
		// Yanked while rolling out.
		return o.stop(ctx, r, store.RolloutCancelled, "the release was withdrawn")
	}
	counts, err := o.Store.RolloutCountsOf(ctx, r.ID)
	if err != nil {
		return err
	}
	reason := ota.HaltReason(
		ota.Health{Succeeded: counts.Succeeded, Failed: counts.Failed, RolledBack: counts.RolledBack},
		ota.Thresholds{MaxFailureRate: float64(r.MaxFailureRate), MaxRollbackRate: float64(r.MaxRollbackRate), MinSample: r.MinSample},
	)
	if reason != "" {
		o.Log.WarnContext(ctx, "rollout halted", "rollout_id", r.ID, "reason", reason)
		return o.stop(ctx, r, store.RolloutHalted, reason)
	}
	// At 100% a rollout keeps offering to screens that connect later, until
	// a newer rollout replaces it (store.CreateRollout completes it then).
	if !r.LastStage() && o.now().Sub(r.StageStartedAt) >= time.Duration(r.SoakSeconds)*time.Second {
		if r, err = o.Store.AdvanceRollout(ctx, r.ID, r.Stage+1); err != nil {
			return err
		}
		o.Log.InfoContext(ctx, "rollout advanced", "rollout_id", r.ID, "percent", r.Percent())
	}
	return o.offer(ctx, r, rel)
}

// offer makes the stage's offers to screens that have not had one.
func (o *OTA) offer(ctx context.Context, r *store.Rollout, rel *store.Release) error {
	candidates, err := o.Store.OTACandidates(ctx, r)
	if err != nil {
		return err
	}
	made := 0
	for _, c := range candidates {
		if made >= offersPerTick {
			break
		}
		if ota.Compare(c.OSVersion, rel.Version) >= 0 || !ota.InStage(r.ID, c.DeviceID, r.Percent()) {
			continue
		}
		a, err := o.Store.CreateAttempt(ctx, store.Attempt{
			RolloutID: r.ID, ReleaseID: rel.ID, DeviceID: c.DeviceID, OrgID: c.OrgID, FromVersion: c.OSVersion,
		})
		if errors.Is(err, store.ErrUpdateInProgress) {
			continue
		}
		if err != nil {
			return err
		}
		start, end := r.WindowStart, r.WindowEnd
		if c.WindowStart != "" {
			start, end = c.WindowStart, c.WindowEnd
		}
		if err := o.Devices.Send(ctx, c.DeviceID, devicewire.TypeOtaOffer, Offer(a, rel, r.Mandatory, start, end)); err != nil {
			// Gone since the candidates were listed: offered again later.
			if _, cerr := o.Store.DeleteAttempt(ctx, a.OfferID); cerr != nil {
				return cerr
			}
			if !errors.Is(err, devicebus.ErrOffline) {
				o.Log.WarnContext(ctx, "send ota offer", "device_id", c.DeviceID, "err", err)
			}
			continue
		}
		made++
	}
	if made > 0 {
		o.Log.InfoContext(ctx, "ota offers sent", "rollout_id", r.ID, "count", made, "percent", r.Percent())
	}
	return nil
}

// stop halts or cancels a rollout and withdraws its open offers.
func (o *OTA) stop(ctx context.Context, r *store.Rollout, status, reason string) error {
	if _, err := o.Store.SetRolloutStatus(ctx, r.ID, status, reason, store.RolloutRunning, store.RolloutPaused); err != nil &&
		!errors.Is(err, store.ErrNotFound) {
		return err
	}
	o.audit(ctx, r, "ota.rollout_"+status, map[string]any{"reason": reason})
	return CancelOffers(ctx, o.Store, o.Devices, r.ID, o.Log)
}

func (o *OTA) audit(ctx context.Context, r *store.Rollout, action string, details map[string]any) {
	if err := o.Store.Audit(ctx, store.AuditEntry{
		ActorType: store.ActorSystem, Action: action, TargetType: "rollout", TargetID: r.ID, Details: details,
	}); err != nil {
		o.Log.WarnContext(ctx, "audit rollout", "rollout_id", r.ID, "err", err)
	}
}

// CancelOffers withdraws a rollout's open offers: each is recorded as
// cancelled, and its screen is told (a screen already installing finishes
// and reports; one that is offline learns when it reconnects, as the offer
// is gone).
func CancelOffers(ctx context.Context, s *store.Store, devices DeviceSender, rolloutID string, log *slog.Logger) error {
	open, err := s.OpenAttempts(ctx, rolloutID)
	if err != nil {
		return err
	}
	for _, a := range open {
		if _, err := s.CancelAttempt(ctx, a.OfferID); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if err := devices.Send(ctx, a.DeviceID, devicewire.TypeOtaCancel, devicewire.OtaCancel{OfferID: a.OfferID}); err != nil &&
			!errors.Is(err, devicebus.ErrOffline) {
			log.WarnContext(ctx, "send ota cancel", "device_id", a.DeviceID, "err", err)
		}
	}
	return nil
}

// VerifyReleaseBundle reads a release's bundle back from storage: its
// checksum and size become the release's (the screens verify both), or the
// release fails when the size is not what the upload declared.
func (o *OTA) VerifyReleaseBundle(ctx context.Context, releaseID string) error {
	rel, err := o.Store.ReleaseByID(ctx, releaseID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if rel.Status != store.ReleaseVerifying {
		return nil
	}
	if o.Objects == nil {
		return errors.New("jobs: no bucket to read the bundle from")
	}
	body, size, err := o.Objects.Get(ctx, rel.BundleKey)
	if errors.Is(err, storage.ErrNotFound) {
		_, err := o.Store.MarkReleaseFailed(ctx, rel.ID, "the bundle is missing from storage")
		return err
	}
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, body)
	if err != nil {
		return fmt.Errorf("read bundle: %w", err)
	}
	if n != size || n != rel.DeclaredSize {
		_, err := o.Store.MarkReleaseFailed(ctx, rel.ID,
			fmt.Sprintf("the bundle is %d bytes; %d were declared", n, rel.DeclaredSize))
		return err
	}
	_, err = o.Store.MarkReleaseReady(ctx, rel.ID, hex.EncodeToString(h.Sum(nil)), n)
	return err
}

// OTATick works OTATickArgs.
type OTATick struct {
	river.WorkerDefaults[OTATickArgs]
	OTA *OTA
}

// Work implements river.Worker.
func (w *OTATick) Work(ctx context.Context, _ *river.Job[OTATickArgs]) error { return w.OTA.Tick(ctx) }

// Timeout implements river.Worker: a tick never outlasts the next.
func (w *OTATick) Timeout(*river.Job[OTATickArgs]) time.Duration { return otaTickEvery }

// VerifyRelease works VerifyReleaseArgs.
type VerifyRelease struct {
	river.WorkerDefaults[VerifyReleaseArgs]
	OTA *OTA
}

// Work implements river.Worker.
func (w *VerifyRelease) Work(ctx context.Context, job *river.Job[VerifyReleaseArgs]) error {
	return w.OTA.VerifyReleaseBundle(ctx, job.Args.ReleaseID)
}

// Timeout implements river.Worker: a bundle is up to a few GiB.
func (w *VerifyRelease) Timeout(*river.Job[VerifyReleaseArgs]) time.Duration { return 30 * time.Minute }

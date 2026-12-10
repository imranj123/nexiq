package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/authz"
	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/ota"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

// OTAJobs schedules OTA work: reading an uploaded bundle back, inside tx's
// transaction.
type OTAJobs interface {
	VerifyRelease(ctx context.Context, tx *store.Store, releaseID string) error
}

type dropOTA struct{}

func (dropOTA) VerifyRelease(context.Context, *store.Store, string) error { return nil }

// bundleLinkTTL is how long a phone's download link for a bundle lasts.
const bundleLinkTTL = 6 * time.Hour

var (
	versionPattern    = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+~-]{0,63}$`)
	compatiblePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)
	hhmmPattern       = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

// ── DTOs ─────────────────────────────────────────────────────────────

// OSRelease is an OS update bundle.
type OSRelease struct {
	RescueApprovedAt string `json:"rescue_approved_at,omitempty" format:"date-time"`
	ID               string `json:"id"`
	Version          string `json:"version"`
	Compatible       string `json:"compatible" doc:"The board family it installs on (RAUC's compatible), e.g. nexiq-signage-rpi4_64."`
	Channel          string `json:"channel" enum:"dev,beta,stable"`
	Status           string `json:"status" enum:"uploading,verifying,ready,failed,yanked"`
	SHA256           string `json:"sha256,omitempty"`
	Size             int64  `json:"size"`
	Notes            string `json:"notes"`
	Error            string `json:"error,omitempty"`
	CreatedAt        string `json:"created_at" format:"date-time"`
	ReadyAt          string `json:"ready_at,omitempty" format:"date-time"`
	YankedAt         string `json:"yanked_at,omitempty" format:"date-time"`
}

func toOSRelease(r *store.Release) OSRelease {
	size := r.Size
	if size == 0 {
		size = r.DeclaredSize
	}
	return OSRelease{
		ID: r.ID, Version: r.Version, Compatible: r.Compatible, Channel: r.Channel, Status: r.Status, SHA256: r.SHA256,
		Size: size, Notes: r.Notes, Error: r.Error, CreatedAt: rfc3339(r.CreatedAt), ReadyAt: timeString(r.ReadyAt),
		YankedAt: timeString(r.YankedAt), RescueApprovedAt: timeString(r.RescueApprovedAt),
	}
}

// OSReleaseCreate starts uploading a bundle.
type OSReleaseCreate struct {
	Version    string `json:"version" minLength:"1" maxLength:"64" doc:"The bundle's version (RAUC_MF_VERSION); newer than what screens run."`
	Compatible string `json:"compatible" minLength:"2" maxLength:"64"`
	Channel    string `json:"channel" enum:"dev,beta,stable"`
	Size       int64  `json:"size" minimum:"1" doc:"The .raucb file's size in bytes."`
	Notes      string `json:"notes,omitempty" maxLength:"4000" doc:"What changed, shown to staff."`
}

// OSReleaseUpload is a new release and the first part URLs to upload its
// bundle to.
type OSReleaseUpload struct {
	Release   OSRelease       `json:"release"`
	PartSize  int64           `json:"part_size"`
	PartCount int32           `json:"part_count"`
	Parts     []UploadPartURL `json:"parts"`
}

// Rollout is a staged offer of a release.
type Rollout struct {
	ID              string        `json:"id"`
	Release         OSRelease     `json:"release"`
	Channel         string        `json:"channel" enum:"dev,beta,stable"`
	Status          string        `json:"status" enum:"running,paused,halted,completed,cancelled"`
	Stages          []int32       `json:"stages"`
	Stage           int           `json:"stage"`
	Percent         int           `json:"percent" doc:"The share of eligible screens offered the release now."`
	StageStartedAt  string        `json:"stage_started_at" format:"date-time"`
	SoakSeconds     int           `json:"soak_seconds"`
	MaxFailureRate  float32       `json:"max_failure_rate"`
	MaxRollbackRate float32       `json:"max_rollback_rate"`
	MinSample       int           `json:"min_sample"`
	Mandatory       bool          `json:"mandatory"`
	WindowStart     string        `json:"window_start,omitempty"`
	WindowEnd       string        `json:"window_end,omitempty"`
	HaltedReason    string        `json:"halted_reason,omitempty"`
	Counts          RolloutCounts `json:"counts"`
	CreatedAt       string        `json:"created_at" format:"date-time"`
	FinishedAt      string        `json:"finished_at,omitempty" format:"date-time"`
}

// RolloutCounts are a rollout's attempts by outcome.
type RolloutCounts = store.RolloutCounts

// RolloutCreate starts a rollout.
type RolloutCreate struct {
	ReleaseID       string   `json:"release_id" maxLength:"64"`
	Stages          []int32  `json:"stages,omitempty" maxItems:"10" doc:"Percent of the fleet at each stage, rising to 100. Default 1, 10, 50, 100."`
	SoakSeconds     *int     `json:"soak_seconds,omitempty" minimum:"0" maximum:"2592000" doc:"How long each stage runs before the next. Default a day."`
	MaxFailureRate  *float32 `json:"max_failure_rate,omitempty" minimum:"0" maximum:"1" doc:"Default 0.05."`
	MaxRollbackRate *float32 `json:"max_rollback_rate,omitempty" minimum:"0" maximum:"1" doc:"Default 0.02."`
	MinSample       int      `json:"min_sample,omitempty" minimum:"1" maximum:"10000" doc:"Finished attempts before the rates count. Default 5."`
	Mandatory       bool     `json:"mandatory,omitempty" doc:"Also reach organizations that turned automatic updates off."`
	WindowStart     string   `json:"window_start,omitempty" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$"`
	WindowEnd       string   `json:"window_end,omitempty" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$"`
}

// UpdateAttempt is one screen's run through an update.
type UpdateAttempt struct {
	OfferID     string   `json:"offer_id"`
	RolloutID   string   `json:"rollout_id,omitempty"`
	Version     string   `json:"version"`
	FromVersion string   `json:"from_version,omitempty"`
	Phase       string   `json:"phase"`
	Progress    *float32 `json:"progress,omitempty"`
	ErrorCode   string   `json:"error_code,omitempty"`
	Error       string   `json:"error,omitempty" doc:"When failed: why, in the screen's words."`
	OfferedAt   string   `json:"offered_at" format:"date-time"`
	UpdatedAt   string   `json:"updated_at" format:"date-time"`
	FinishedAt  string   `json:"finished_at,omitempty" format:"date-time"`
}

// UpdatePolicy is how an organization's screens take updates.
type UpdatePolicy struct {
	Channel     string `json:"channel" enum:"dev,beta,stable" doc:"beta also takes stable releases; dev is for NEXIQ's own organizations."`
	AutoUpdate  bool   `json:"auto_update" doc:"Take rollouts as they come. Off: only mandatory ones, and what someone starts."`
	WindowStart string `json:"window_start,omitempty" doc:"Install only between these times, in each screen's time zone."`
	WindowEnd   string `json:"window_end,omitempty"`
}

// UpdatePolicyPatch changes the update policy.
type UpdatePolicyPatch struct {
	Channel     *string          `json:"channel,omitempty" enum:"beta,stable"`
	AutoUpdate  *bool            `json:"auto_update,omitempty"`
	WindowStart Nullable[string] `json:"window_start,omitzero" doc:"HH:MM; null for any time (with window_end)."`
	WindowEnd   Nullable[string] `json:"window_end,omitzero"`
}

// DeviceUpdate is what a screen runs and what it could run.
type DeviceUpdate struct {
	Version    string         `json:"version,omitempty" doc:"The OS version it runs."`
	Slot       string         `json:"slot,omitempty"`
	Compatible string         `json:"compatible,omitempty"`
	CanUpdate  bool           `json:"can_update" doc:"It takes updates (its software supports it)."`
	Available  *OSRelease     `json:"available,omitempty" doc:"A newer release on the organization's channel."`
	InProgress *UpdateAttempt `json:"in_progress,omitempty"`
	// DownloadURL fetches the available bundle, for a phone to carry to a
	// screen that cannot reach the cloud (publishers and up).
	DownloadURL string `json:"download_url,omitempty"`
}

// ── Registration ─────────────────────────────────────────────────────

type ReleaseIDPath struct {
	ID string `path:"id" maxLength:"64"`
}

type RolloutIDPath struct {
	ID string `path:"id" maxLength:"64"`
}

func (s *server) registerOTA(api huma.API) {
	nf := withErrors(http.StatusNotFound)
	conflict := withErrors(http.StatusConflict)
	huma.Register(api, operation("list-os-releases", http.MethodGet, "/v1/platform/os-releases", "OS releases", "updates"),
		s.listReleases)
	huma.Register(api, operation("create-os-release", http.MethodPost, "/v1/platform/os-releases",
		"Upload an OS update bundle", "updates", withStatus(http.StatusCreated), conflict,
		withDescription("Upload the .raucb to the part URLs, then complete it: NEXIQ reads it back for its checksum before it can be rolled out.")),
		s.createRelease)
	huma.Register(api, operation("sign-os-release-parts", http.MethodPost, "/v1/platform/os-releases/{id}/parts",
		"More part URLs for a release upload", "updates", nf), s.signReleaseParts)
	huma.Register(api, operation("complete-os-release-upload", http.MethodPost, "/v1/platform/os-releases/{id}/complete",
		"Finish uploading a release", "updates", nf, withErrors(http.StatusBadRequest)), s.completeRelease)
	huma.Register(api, operation("approve-rescue-release", http.MethodPost, "/v1/platform/os-releases/{id}/rescue-approval",
		"Approve or revoke a rescue release", "updates", nf, conflict), s.approveRescueRelease)
	huma.Register(api, operation("yank-os-release", http.MethodPost, "/v1/platform/os-releases/{id}/yank",
		"Withdraw a release", "updates", nf, conflict,
		withDescription("No new offers; its rollouts stop and open offers are withdrawn.")), s.yankRelease)
	huma.Register(api, operation("list-rollouts", http.MethodGet, "/v1/platform/rollouts", "Rollouts", "updates"), s.listRollouts)
	huma.Register(api, operation("get-rollout", http.MethodGet, "/v1/platform/rollouts/{id}", "One rollout", "updates", nf),
		s.getRollout)
	huma.Register(api, operation("create-rollout", http.MethodPost, "/v1/platform/rollouts", "Roll a release out", "updates",
		withStatus(http.StatusCreated), conflict, withErrors(http.StatusUnprocessableEntity)), s.createRollout)
	for _, a := range []struct{ id, verb, summary string }{
		{"pause-rollout", "pause", "Pause a rollout"},
		{"resume-rollout", "resume", "Resume a paused rollout"},
		{"cancel-rollout", "cancel", "Stop a rollout and withdraw its open offers"},
	} {
		huma.Register(api, operation(a.id, http.MethodPost, "/v1/platform/rollouts/{id}/"+a.verb, a.summary, "updates", nf, conflict),
			func(ctx context.Context, in *RolloutIDPath) (*bodyOut[Rollout], error) {
				return s.changeRollout(ctx, in.ID, a.verb)
			})
	}
	s.registerOTAFreeze(api)
	huma.Register(api, operation("list-platform-device-updates", http.MethodGet, "/v1/platform/devices/{id}/updates",
		"A unit's update history", "updates"), s.platformDeviceUpdates)

	huma.Register(api, operation("get-update-policy", http.MethodGet, "/v1/org/updates", "How the screens take OS updates", "updates"),
		s.getUpdatePolicy)
	huma.Register(api, operation("update-update-policy", http.MethodPatch, "/v1/org/updates", "Change how the screens take OS updates",
		"updates"), s.updateUpdatePolicy)
	huma.Register(api, operation("get-device-update", http.MethodGet, "/v1/devices/{id}/update", "A screen's OS and its available update",
		"updates", nf), s.getDeviceUpdate)
	huma.Register(api, operation("update-device-os", http.MethodPost, "/v1/devices/{id}/update", "Update a screen's OS now",
		"updates", nf, conflict, withStatus(http.StatusAccepted),
		withDescription("Offers the newest release on the organization's channel. It installs in the organization's window, if it has one.")),
		s.updateDeviceOS)
	huma.Register(api, operation("list-device-updates", http.MethodGet, "/v1/devices/{id}/updates", "A screen's update history",
		"updates", nf), s.listDeviceUpdates)
}

type rescueApprovalInput struct {
	ReleaseIDPath
	Body struct {
		Approved bool `json:"approved"`
	}
}

func (s *server) approveRescueRelease(ctx context.Context, in *rescueApprovalInput) (*bodyOut[OSRelease], error) {
	var rel *store.Release
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		var err error
		rel, err = tx.ApproveRescue(ctx, in.ID, caller(ctx).User().ID, in.Body.Approved)
		if err != nil {
			return err
		}
		return s.auditIn(ctx, tx, "", "ota.rescue_approval", "os_release", rel.ID, map[string]any{"approved": in.Body.Approved})
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, huma.Error409Conflict("Rescue requires a ready release without a halted rollout.")
	}
	if err != nil {
		return nil, err
	}
	return &bodyOut[OSRelease]{Body: toOSRelease(rel)}, nil
}

// ── Releases ─────────────────────────────────────────────────────────

func (s *server) listReleases(ctx context.Context, in *struct {
	Compatible string `query:"compatible" maxLength:"64"`
	Channel    string `query:"channel" enum:"dev,beta,stable"`
},
) (*bodyOut[[]OSRelease], error) {
	list, err := s.store.Releases(ctx, in.Compatible, in.Channel)
	if err != nil {
		return nil, err
	}
	out := make([]OSRelease, len(list))
	for i, r := range list {
		out[i] = toOSRelease(r)
	}
	return &bodyOut[[]OSRelease]{Body: out}, nil
}

func releaseMultipart(r *store.Release) multipart {
	return multipart{Key: r.BundleKey, UploadID: r.UploadID, Size: r.DeclaredSize, PartSize: partSizeFor(r.DeclaredSize)}
}

func (s *server) createRelease(ctx context.Context, in *struct{ Body OSReleaseCreate }) (*bodyOut[OSReleaseUpload], error) {
	if err := s.needStorage(); err != nil {
		return nil, err
	}
	b := in.Body
	if !versionPattern.MatchString(b.Version) || !compatiblePattern.MatchString(b.Compatible) {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation,
			"A version is letters, digits and . + ~ -; a compatible is lower-case letters, digits, _ and -.")
	}
	if b.Size > MaxUploadBytes {
		return nil, problem(http.StatusRequestEntityTooLarge, CodePayloadTooLarge, "A bundle is at most 4 GiB.")
	}
	key := "ota/" + b.Compatible + "/" + b.Version + ".raucb"
	uploadID, err := s.objects.CreateMultipart(ctx, key, "application/octet-stream")
	if err != nil {
		return nil, err
	}
	rel, err := s.store.CreateRelease(ctx, store.NewRelease{
		Version: b.Version, Compatible: b.Compatible, Channel: b.Channel, Notes: strings.TrimSpace(b.Notes),
		DeclaredSize: b.Size, BundleKey: key, UploadID: uploadID, CreatedBy: caller(ctx).User().ID,
	})
	if err != nil {
		_ = s.objects.AbortMultipart(ctx, key, uploadID)
		if errors.Is(err, store.ErrReleaseExists) {
			return nil, problem(http.StatusConflict, CodeConflict, "That version exists for that board family.")
		}
		return nil, err
	}
	mp := releaseMultipart(rel)
	count := partCount(mp.Size, mp.PartSize)
	parts, err := s.signParts(ctx, mp, 1, min(count, partsPerCall))
	if err != nil {
		return nil, err
	}
	if err := s.auditIn(ctx, s.store, "", "ota.release_created", "os_release", rel.ID,
		map[string]any{"version": rel.Version, "compatible": rel.Compatible, "channel": rel.Channel}); err != nil {
		return nil, err
	}
	return &bodyOut[OSReleaseUpload]{Body: OSReleaseUpload{
		Release: toOSRelease(rel), PartSize: mp.PartSize, PartCount: count, Parts: parts,
	}}, nil
}

// uploadingRelease loads a release whose bundle is still being uploaded.
func (s *server) uploadingRelease(ctx context.Context, id string) (*store.Release, error) {
	rel, err := s.store.ReleaseByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The release")
	}
	if err != nil {
		return nil, err
	}
	if rel.Status != store.ReleaseUploading {
		return nil, problem(http.StatusConflict, CodeConflict, "The release is no longer uploading.")
	}
	return rel, nil
}

func (s *server) signReleaseParts(ctx context.Context, in *struct {
	ReleaseIDPath
	Body UploadPartsRequest
},
) (*struct{ Body UploadParts }, error) {
	if err := s.needStorage(); err != nil {
		return nil, err
	}
	rel, err := s.uploadingRelease(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	mp := releaseMultipart(rel)
	count := partCount(mp.Size, mp.PartSize)
	from, to := in.Body.From, in.Body.To
	if from > to || to > count || to-from >= partsPerCall {
		return nil, problem(http.StatusBadRequest, CodeValidation,
			fmt.Sprintf("Ask for parts from 1 to %d, at most %d at a time.", count, partsPerCall))
	}
	parts, err := s.signParts(ctx, mp, from, to)
	if err != nil {
		return nil, err
	}
	return &struct{ Body UploadParts }{Body: UploadParts{Parts: parts}}, nil
}

func (s *server) completeRelease(ctx context.Context, in *struct {
	ReleaseIDPath
	Body UploadComplete
},
) (*bodyOut[OSRelease], error) {
	if err := s.needStorage(); err != nil {
		return nil, err
	}
	rel, err := s.uploadingRelease(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if err := s.joinParts(ctx, releaseMultipart(rel), in.Body.Parts); err != nil {
		return nil, err
	}
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		if rel, err = tx.MarkReleaseVerifying(ctx, rel.ID); err != nil {
			return err
		}
		return s.otaJobs.VerifyRelease(ctx, tx, rel.ID)
	})
	if err != nil {
		return nil, err
	}
	return &bodyOut[OSRelease]{Body: toOSRelease(rel)}, nil
}

func (s *server) yankRelease(ctx context.Context, in *ReleaseIDPath) (*bodyOut[OSRelease], error) {
	rel, err := s.store.YankRelease(ctx, in.ID)
	if errors.Is(err, store.ErrNotFound) {
		if _, gerr := s.store.ReleaseByID(ctx, in.ID); errors.Is(gerr, store.ErrNotFound) {
			return nil, notFound("The release")
		}
		return nil, problem(http.StatusConflict, CodeConflict, "Only a ready release can be withdrawn.")
	}
	if err != nil {
		return nil, err
	}
	rollouts, err := s.store.Rollouts(ctx, true)
	if err != nil {
		return nil, err
	}
	for _, r := range rollouts {
		if r.ReleaseID == rel.ID {
			if _, err := s.stopRollout(ctx, r.ID, store.RolloutCancelled, "the release was withdrawn"); err != nil {
				return nil, err
			}
		}
	}
	if err := s.auditIn(ctx, s.store, "", "ota.release_yanked", "os_release", rel.ID, nil); err != nil {
		return nil, err
	}
	return &bodyOut[OSRelease]{Body: toOSRelease(rel)}, nil
}

// ── Rollouts ─────────────────────────────────────────────────────────

func (s *server) rolloutOut(ctx context.Context, r *store.Rollout) (Rollout, error) {
	rel, err := s.store.ReleaseByID(ctx, r.ReleaseID)
	if err != nil {
		return Rollout{}, err
	}
	counts, err := s.store.RolloutCountsOf(ctx, r.ID)
	if err != nil {
		return Rollout{}, err
	}
	return Rollout{
		ID: r.ID, Release: toOSRelease(rel), Channel: r.Channel, Status: r.Status, Stages: r.Stages, Stage: r.Stage,
		Percent: r.Percent(), StageStartedAt: rfc3339(r.StageStartedAt), SoakSeconds: r.SoakSeconds,
		MaxFailureRate: r.MaxFailureRate, MaxRollbackRate: r.MaxRollbackRate, MinSample: r.MinSample,
		Mandatory: r.Mandatory, WindowStart: r.WindowStart, WindowEnd: r.WindowEnd, HaltedReason: r.HaltedReason,
		Counts: counts, CreatedAt: rfc3339(r.CreatedAt), FinishedAt: timeString(r.FinishedAt),
	}, nil
}

func (s *server) listRollouts(ctx context.Context, in *struct {
	Active bool `query:"active" doc:"Only running and paused ones."`
},
) (*bodyOut[[]Rollout], error) {
	list, err := s.store.Rollouts(ctx, in.Active)
	if err != nil {
		return nil, err
	}
	out := make([]Rollout, len(list))
	for i, r := range list {
		if out[i], err = s.rolloutOut(ctx, r); err != nil {
			return nil, err
		}
	}
	return &bodyOut[[]Rollout]{Body: out}, nil
}

func (s *server) getRollout(ctx context.Context, in *RolloutIDPath) (*bodyOut[Rollout], error) {
	r, err := s.store.RolloutByID(ctx, in.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The rollout")
	}
	if err != nil {
		return nil, err
	}
	out, err := s.rolloutOut(ctx, r)
	if err != nil {
		return nil, err
	}
	return &bodyOut[Rollout]{Body: out}, nil
}

func (s *server) createRollout(ctx context.Context, in *struct{ Body RolloutCreate }) (*bodyOut[Rollout], error) {
	if err := s.refuseWhileFrozen(ctx); err != nil {
		return nil, err
	}
	b := in.Body
	n := store.NewRollout{
		ReleaseID: b.ReleaseID, Stages: b.Stages, SoakSeconds: 24 * 3600, MaxFailureRate: 0.05, MaxRollbackRate: 0.02,
		MinSample: b.MinSample, Mandatory: b.Mandatory, WindowStart: b.WindowStart, WindowEnd: b.WindowEnd,
		CreatedBy: caller(ctx).User().ID,
	}
	if len(n.Stages) == 0 {
		n.Stages = []int32{1, 10, 50, 100}
	}
	if !ota.ValidStages(n.Stages) {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "Stages are rising percentages that end at 100, such as 1, 10, 50, 100.")
	}
	if (b.WindowStart == "") != (b.WindowEnd == "") {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "Give the window's start and end, or neither.")
	}
	if b.SoakSeconds != nil {
		n.SoakSeconds = *b.SoakSeconds
	}
	if b.MaxFailureRate != nil {
		n.MaxFailureRate = *b.MaxFailureRate
	}
	if b.MaxRollbackRate != nil {
		n.MaxRollbackRate = *b.MaxRollbackRate
	}
	r, err := s.store.CreateRollout(ctx, n)
	switch {
	case errors.Is(err, store.ErrRolloutActive):
		return nil, problem(http.StatusConflict, CodeConflict, "A rollout is already running or paused for that board family and channel.")
	case errors.Is(err, store.ErrNotFound):
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "Only a ready release can be rolled out.")
	case err != nil:
		return nil, err
	}
	if err := s.auditIn(ctx, s.store, "", "ota.rollout_started", "rollout", r.ID,
		map[string]any{"release": r.ReleaseID, "stages": r.Stages, "mandatory": r.Mandatory}); err != nil {
		return nil, err
	}
	out, err := s.rolloutOut(ctx, r)
	if err != nil {
		return nil, err
	}
	return &bodyOut[Rollout]{Body: out}, nil
}

// stopRollout ends a rollout and withdraws its open offers.
func (s *server) stopRollout(ctx context.Context, id, status, reason string) (*store.Rollout, error) {
	r, err := s.store.SetRolloutStatus(ctx, id, status, reason, store.RolloutRunning, store.RolloutPaused)
	if err != nil {
		return nil, err
	}
	return r, s.withdrawOffers(ctx, id)
}

// withdrawOffers cancels a rollout's open offers and tells the screens.
func (s *server) withdrawOffers(ctx context.Context, rolloutID string) error {
	open, err := s.store.OpenAttempts(ctx, rolloutID)
	if err != nil {
		return err
	}
	for _, a := range open {
		if _, err := s.store.CancelAttempt(ctx, a.OfferID); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if s.link != nil {
			if err := s.link.Send(ctx, a.DeviceID, devicewire.TypeOtaCancel, devicewire.OtaCancel{OfferID: a.OfferID}); err != nil &&
				!errors.Is(err, devicebus.ErrOffline) {
				s.log.WarnContext(ctx, "send ota cancel", "device_id", a.DeviceID, "err", err)
			}
		}
	}
	return nil
}

func (s *server) changeRollout(ctx context.Context, id, verb string) (*bodyOut[Rollout], error) {
	var (
		r   *store.Rollout
		err error
	)
	switch verb {
	case "pause":
		r, err = s.store.SetRolloutStatus(ctx, id, store.RolloutPaused, "", store.RolloutRunning)
	case "resume":
		if err := s.refuseWhileFrozen(ctx); err != nil {
			return nil, err
		}
		r, err = s.store.SetRolloutStatus(ctx, id, store.RolloutRunning, "", store.RolloutPaused)
	case "cancel":
		r, err = s.stopRollout(ctx, id, store.RolloutCancelled, "")
	}
	if errors.Is(err, store.ErrNotFound) {
		if _, gerr := s.store.RolloutByID(ctx, id); errors.Is(gerr, store.ErrNotFound) {
			return nil, notFound("The rollout")
		}
		return nil, problem(http.StatusConflict, CodeConflict, "The rollout can't be changed that way now.")
	}
	if err != nil {
		return nil, err
	}
	if err := s.auditIn(ctx, s.store, "", "ota.rollout_"+verb, "rollout", r.ID, nil); err != nil {
		return nil, err
	}
	out, err := s.rolloutOut(ctx, r)
	if err != nil {
		return nil, err
	}
	return &bodyOut[Rollout]{Body: out}, nil
}

// ── Attempts ─────────────────────────────────────────────────────────

func (s *server) attemptsOut(ctx context.Context, list []*store.Attempt) ([]UpdateAttempt, error) {
	versions := map[string]string{}
	out := make([]UpdateAttempt, len(list))
	for i, a := range list {
		v, ok := versions[a.ReleaseID]
		if !ok {
			rel, err := s.store.ReleaseByID(ctx, a.ReleaseID)
			if err != nil {
				return nil, err
			}
			v = rel.Version
			versions[a.ReleaseID] = v
		}
		out[i] = toUpdateAttempt(a, v)
	}
	return out, nil
}

func toUpdateAttempt(a *store.Attempt, version string) UpdateAttempt {
	return UpdateAttempt{
		OfferID: a.OfferID, RolloutID: a.RolloutID, Version: version, FromVersion: a.FromVersion, Phase: a.Phase,
		Progress: a.Progress, ErrorCode: a.ErrorCode, Error: a.Error, OfferedAt: rfc3339(a.OfferedAt), UpdatedAt: rfc3339(a.UpdatedAt),
		FinishedAt: timeString(a.FinishedAt),
	}
}

func (s *server) platformDeviceUpdates(ctx context.Context, in *idInput) (*bodyOut[[]UpdateAttempt], error) {
	list, err := s.store.DeviceAttempts(ctx, "", in.ID, 50)
	if err != nil {
		return nil, err
	}
	out, err := s.attemptsOut(ctx, list)
	if err != nil {
		return nil, err
	}
	return &bodyOut[[]UpdateAttempt]{Body: out}, nil
}

// ── The organization's updates ───────────────────────────────────────

func toUpdatePolicy(p store.UpdatePolicy) UpdatePolicy {
	return UpdatePolicy{Channel: p.Channel, AutoUpdate: p.AutoUpdate, WindowStart: p.WindowStart, WindowEnd: p.WindowEnd}
}

func (s *server) getUpdatePolicy(ctx context.Context, _ *struct{}) (*bodyOut[UpdatePolicy], error) {
	p, err := s.store.UpdatePolicyOf(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	return &bodyOut[UpdatePolicy]{Body: toUpdatePolicy(p)}, nil
}

func (s *server) updateUpdatePolicy(ctx context.Context, in *struct{ Body UpdatePolicyPatch }) (*bodyOut[UpdatePolicy], error) {
	p, err := s.store.UpdatePolicyOf(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	b := in.Body
	if b.Channel != nil {
		p.Channel = *b.Channel
	}
	if b.AutoUpdate != nil {
		p.AutoUpdate = *b.AutoUpdate
	}
	if b.WindowStart.Set {
		p.WindowStart = b.WindowStart.Value
	}
	if b.WindowEnd.Set {
		p.WindowEnd = b.WindowEnd.Value
	}
	if (p.WindowStart == "") != (p.WindowEnd == "") ||
		(p.WindowStart != "" && (!hhmmPattern.MatchString(p.WindowStart) || !hhmmPattern.MatchString(p.WindowEnd))) {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A window is a start and an end, each HH:MM, or neither.")
	}
	if p, err = s.store.SetUpdatePolicy(ctx, orgID(ctx), p); err != nil {
		return nil, err
	}
	if err := s.audit(ctx, "org.update_policy_changed", "org", orgID(ctx), map[string]any{
		"channel": p.Channel, "auto_update": p.AutoUpdate, "window_start": p.WindowStart, "window_end": p.WindowEnd,
	}); err != nil {
		return nil, err
	}
	return &bodyOut[UpdatePolicy]{Body: toUpdatePolicy(p)}, nil
}

// availableFor is the newest release a screen could move to on the
// organization's channel, or nil.
func (s *server) availableFor(ctx context.Context, d *store.Device, channel string) (*store.Release, error) {
	if d.Compatible == "" {
		return nil, nil
	}
	rel, err := s.store.LatestRelease(ctx, d.Compatible, channel)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if ota.Compare(osVersion(d), rel.Version) >= 0 {
		return nil, nil
	}
	return rel, nil
}

func osVersion(d *store.Device) string {
	v, _ := d.Versions["os"].(string)
	return v
}

func (s *server) getDeviceUpdate(ctx context.Context, in *deviceIDPath) (*bodyOut[DeviceUpdate], error) {
	d, err := s.visibleDevice(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	p, err := s.store.UpdatePolicyOf(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	out := DeviceUpdate{
		Version: osVersion(d), Slot: d.Slot, Compatible: d.Compatible,
		CanUpdate: d.Compatible != "" && containsString(d.Capabilities, "ota"),
	}
	rel, err := s.availableFor(ctx, d, p.Channel)
	if err != nil {
		return nil, err
	}
	if rel != nil {
		r := toOSRelease(rel)
		out.Available = &r
		if s.objects != nil && authz.AtLeast(caller(ctx).Role(), store.RolePublisher) {
			if out.DownloadURL, err = s.objects.PresignGet(ctx, rel.BundleKey, bundleLinkTTL,
				rel.Compatible+"-"+rel.Version+".raucb"); err != nil {
				return nil, err
			}
		}
	}
	history, err := s.store.DeviceAttempts(ctx, orgID(ctx), d.ID, 1)
	if err != nil {
		return nil, err
	}
	if len(history) == 1 && !history[0].Finished() {
		list, err := s.attemptsOut(ctx, history)
		if err != nil {
			return nil, err
		}
		out.InProgress = &list[0]
	}
	return &bodyOut[DeviceUpdate]{Body: out}, nil
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *server) updateDeviceOS(ctx context.Context, in *deviceIDPath) (*bodyOut[UpdateAttempt], error) {
	d, err := s.visibleDevice(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if d.Compatible == "" || !containsString(d.Capabilities, "ota") {
		return nil, problem(http.StatusConflict, CodeConflict, "This screen's software can't update itself. Reflash it.")
	}
	if err := s.refuseWhileFrozen(ctx); err != nil {
		return nil, err
	}
	p, err := s.store.UpdatePolicyOf(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	rel, err := s.availableFor(ctx, d, p.Channel)
	if err != nil {
		return nil, err
	}
	if rel == nil {
		return nil, problem(http.StatusConflict, CodeConflict, "The screen already runs the newest release.")
	}
	if s.link == nil {
		return nil, problem(http.StatusConflict, CodeDeviceOffline, "The screen isn't connected. Update it from the phone instead.")
	}
	if online, err := s.link.Online(ctx, d.ID); err != nil {
		return nil, err
	} else if !online {
		return nil, problem(http.StatusConflict, CodeDeviceOffline, "The screen isn't connected. Update it from the phone instead.")
	}
	a, err := s.store.CreateAttempt(ctx, store.Attempt{
		ReleaseID: rel.ID, DeviceID: d.ID, OrgID: d.OrgID, FromVersion: osVersion(d), RequestedBy: caller(ctx).User().ID,
	})
	if errors.Is(err, store.ErrUpdateInProgress) {
		return nil, problem(http.StatusConflict, CodeConflict, "An update is already under way on this screen.")
	}
	if err != nil {
		return nil, err
	}
	offer := devicewire.OtaOffer{
		OfferID: a.OfferID, Version: rel.Version, Channel: rel.Channel, Compatible: rel.Compatible,
		Bundle: devicewire.Bundle{SHA256: rel.SHA256, Size: rel.Size},
		// Someone asked for it: it isn't the screen's to put off.
		Mandatory: true, Authorization: "management",
	}
	if p.WindowStart != "" {
		offer.Window = &devicewire.Window{Start: p.WindowStart, End: p.WindowEnd}
	}
	if err := s.link.Send(ctx, d.ID, devicewire.TypeOtaOffer, offer); err != nil {
		_, _ = s.store.DeleteAttempt(ctx, a.OfferID)
		if errors.Is(err, devicebus.ErrOffline) {
			return nil, problem(http.StatusConflict, CodeDeviceOffline, "The screen isn't connected. Update it from the phone instead.")
		}
		return nil, err
	}
	if err := s.audit(ctx, "device.update_requested", "device", d.ID, map[string]any{"version": rel.Version}); err != nil {
		return nil, err
	}
	return &bodyOut[UpdateAttempt]{Body: toUpdateAttempt(a, rel.Version)}, nil
}

func (s *server) listDeviceUpdates(ctx context.Context, in *deviceIDPath) (*bodyOut[[]UpdateAttempt], error) {
	d, err := s.visibleDevice(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	list, err := s.store.DeviceAttempts(ctx, orgID(ctx), d.ID, 50)
	if err != nil {
		return nil, err
	}
	out, err := s.attemptsOut(ctx, list)
	if err != nil {
		return nil, err
	}
	return &bodyOut[[]UpdateAttempt]{Body: out}, nil
}

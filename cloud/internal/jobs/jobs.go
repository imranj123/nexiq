// Package jobs runs background work on River, a Postgres-backed job queue:
// retries, uniqueness and leader-elected periodic jobs come from the same
// database as everything else.
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/store"
)

// maintenanceEvery is how often housekeeping runs.
const maintenanceEvery = 15 * time.Minute

// MaintenanceArgs is the periodic housekeeping job.
type MaintenanceArgs struct{}

// Kind implements river.JobArgs.
func (MaintenanceArgs) Kind() string { return "maintenance" }

// Retention of what maintenance purges.
const (
	// DeletedOrgGrace is how long a deleted organization can be restored.
	DeletedOrgGrace = 30 * 24 * time.Hour
	// AuditRetention is how long the audit trail is kept.
	AuditRetention = 2 * 365 * 24 * time.Hour
	// FleetHistoryRetention is how long hourly fleet counts are kept.
	FleetHistoryRetention = 90 * 24 * time.Hour
)

// Maintenance purges what the system no longer needs: expired sessions, old
// rate-limit windows, delivered device messages, gateway replicas that died
// without saying goodbye, organizations past their deletion grace period and
// audit entries past retention. It also takes the hour's fleet snapshot
// (the first run in each hour records it) and drops old ones.
type Maintenance struct {
	river.WorkerDefaults[MaintenanceArgs]
	Store *store.Store
	Bus   *devicebus.Bus
	Log   *slog.Logger
}

// Work implements river.Worker.
func (m *Maintenance) Work(ctx context.Context, _ *river.Job[MaintenanceArgs]) error {
	sessions, err := m.Store.PurgeExpiredSessions(ctx)
	if err != nil {
		return fmt.Errorf("purge sessions: %w", err)
	}
	limits, err := m.Store.PurgeRateLimits(ctx, 24*time.Hour)
	if err != nil {
		return fmt.Errorf("purge rate limits: %w", err)
	}
	keys, err := m.Store.PurgeIdempotencyKeys(ctx, 24*time.Hour)
	if err != nil {
		return fmt.Errorf("purge idempotency keys: %w", err)
	}
	messages, gateways, err := m.Bus.Purge(ctx, time.Hour)
	if err != nil {
		return fmt.Errorf("purge device bus: %w", err)
	}
	orgs, err := m.Store.PurgeDeletedOrgs(ctx, DeletedOrgGrace)
	if err != nil {
		return fmt.Errorf("purge deleted organizations: %w", err)
	}
	for _, id := range orgs {
		if err := m.Store.Audit(ctx, store.AuditEntry{
			OrgID: id, ActorType: store.ActorSystem,
			Action: "org.purged", TargetType: "org", TargetID: id,
		}); err != nil {
			return err
		}
	}
	audit, err := m.Store.PurgeAudit(ctx, AuditRetention)
	if err != nil {
		return fmt.Errorf("purge audit: %w", err)
	}
	now := time.Now()
	if err := m.Store.SnapshotFleet(ctx, now); err != nil {
		return fmt.Errorf("snapshot fleet: %w", err)
	}
	snapshots, err := m.Store.PurgeFleetSnapshots(ctx, now.Add(-FleetHistoryRetention))
	if err != nil {
		return fmt.Errorf("purge fleet snapshots: %w", err)
	}
	partsMade, partsDropped, err := m.Store.MaintainPlayPartitions(ctx, now)
	if err != nil {
		return fmt.Errorf("play event partitions: %w", err)
	}
	expired, err := m.Store.ExpireCommands(ctx)
	if err != nil {
		return fmt.Errorf("expire device commands: %w", err)
	}
	commands, err := m.Store.PurgeCommands(ctx, now.Add(-CommandRetention))
	if err != nil {
		return fmt.Errorf("purge device commands: %w", err)
	}
	m.Log.InfoContext(ctx, "maintenance done",
		"sessions", sessions, "rate_limits", limits, "idempotency_keys", keys, "device_messages", messages, "dead_gateways", gateways,
		"purged_orgs", len(orgs), "audit_entries", audit, "fleet_snapshots", snapshots,
		"expired_commands", expired, "purged_commands", commands,
		"play_partitions_created", partsMade, "play_partitions_dropped", partsDropped)
	return nil
}

// CommandRetention is how long a screen's finished commands stay in its history.
const CommandRetention = 30 * 24 * time.Hour

// SendEmailArgs is one email to render and send.
type SendEmailArgs struct {
	mail.Message
}

// Kind implements river.JobArgs.
func (SendEmailArgs) Kind() string { return "send_email" }

// InsertOpts implements river.JobArgsWithInsertOpts: mail has its own
// queue, so a slow SMTP server never holds up housekeeping, and gives up
// after a day of retries.
func (SendEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: queueMail, MaxAttempts: 12}
}

const queueMail = "mail"

// SendEmail renders and sends a message.
type SendEmail struct {
	river.WorkerDefaults[SendEmailArgs]
	Sender mail.Sender
}

// Work implements river.Worker.
func (w *SendEmail) Work(ctx context.Context, job *river.Job[SendEmailArgs]) error {
	r, err := mail.Render(job.Args.Message)
	if err != nil {
		// A template that does not render never will: do not retry.
		return river.JobCancel(err)
	}
	return w.Sender.Send(ctx, job.Args.To, r)
}

// Queue enqueues work from the API: email, and media to process. Enqueueing
// inside a store transaction commits the job with the data it refers to, or
// neither.
type Queue struct {
	client *river.Client[pgx.Tx]
}

// MailQueue is the Queue under the name the API's Mailer knew it by.
type MailQueue = Queue

// NewQueue returns an insert-only queue client.
func NewQueue(pool *pgxpool.Pool) (*Queue, error) {
	c, err := river.NewClient(riverpgxv5.New(pool), &river.Config{})
	if err != nil {
		return nil, err
	}
	return &Queue{client: c}, nil
}

// NewMailQueue is NewQueue.
func NewMailQueue(pool *pgxpool.Pool) (*Queue, error) { return NewQueue(pool) }

// Enqueue schedules m, in tx's transaction when it has one.
func (q *Queue) Enqueue(ctx context.Context, tx *store.Store, m mail.Message) error {
	return q.insert(ctx, tx, SendEmailArgs{Message: m})
}

// ProcessMedia schedules an uploaded file, at sourceKey in storage, for
// processing.
func (q *Queue) ProcessMedia(ctx context.Context, tx *store.Store, orgID, mediaID, sourceKey string) error {
	return q.insert(ctx, tx, ProcessMediaArgs{OrgID: orgID, MediaID: mediaID, SourceKey: sourceKey})
}

// ImportMedia schedules fetching a media item's URL into storage.
func (q *Queue) ImportMedia(ctx context.Context, tx *store.Store, orgID, mediaID string) error {
	return q.insert(ctx, tx, ImportMediaArgs{OrgID: orgID, MediaID: mediaID})
}

func (q *Queue) OptimizeVideo720(ctx context.Context, s *store.Store, orgID, mediaID string) error {
	return q.insert(ctx, s, OptimizeVideo720Args{OrgID: orgID, MediaID: mediaID})
}

func (q *Queue) insert(ctx context.Context, tx *store.Store, args river.JobArgs) error {
	if t := tx.Tx(); t != nil {
		_, err := q.client.InsertTx(ctx, t, args, nil)
		return err
	}
	_, err := q.client.Insert(ctx, args, nil)
	return err
}

// Worker is the background job runner of `nexiq-cloud worker`.
type Worker struct {
	client *river.Client[pgx.Tx]
}

// WorkerDeps are what `nexiq-cloud worker` works with.
type WorkerDeps struct {
	Store *store.Store
	Bus   *devicebus.Bus
	Mail  mail.Sender
	// Billing is the payment provider; nil when online payment is not set
	// up.
	Billing billing.Provider
	// Objects is the bucket OTA bundles are read from; nil without one.
	Objects *storage.Store
	Log     *slog.Logger
}

// NewWorker builds the job runner of `nexiq-cloud worker`: housekeeping,
// email, billing and OTA rollouts.
func NewWorker(pool *pgxpool.Pool, d WorkerDeps) (*Worker, error) {
	queue, err := NewQueue(pool)
	if err != nil {
		return nil, err
	}
	b := &Billing{Store: d.Store, Provider: d.Billing, Log: d.Log}
	o := &OTA{Store: d.Store, Devices: d.Bus, Objects: d.Objects, Log: d.Log}
	workers := river.NewWorkers()
	river.AddWorker(workers, &Maintenance{Store: d.Store, Bus: d.Bus, Log: d.Log})
	river.AddWorker(workers, &SendEmail{Sender: d.Mail})
	river.AddWorker(workers, &BillingEvent{Billing: b})
	river.AddWorker(workers, &StripeEvent{Billing: b})
	river.AddWorker(workers, &BillingSync{Billing: b})
	river.AddWorker(workers, &BillingReconcile{Billing: b, Queue: queue})
	river.AddWorker(workers, &OTATick{OTA: o})
	river.AddWorker(workers, &VerifyRelease{OTA: o})
	return newWorker(pool, workers, d.Log, map[string]river.QueueConfig{
		river.QueueDefault: {MaxWorkers: 10},
		queueMail:          {MaxWorkers: 5},
		queueBilling:       {MaxWorkers: 2},
		queueOTA:           {MaxWorkers: 2},
	})
}

// NewMediaWorker builds the job runner of `nexiq-cloud media-worker`: the
// media queue only, concurrency files at a time.
func NewMediaWorker(pool *pgxpool.Pool, m *Media, concurrency int) (*Worker, error) {
	queue, err := NewQueue(pool)
	if err != nil {
		return nil, err
	}
	workers := river.NewWorkers()
	river.AddWorker(workers, &ProcessMedia{Media: m})
	river.AddWorker(workers, &ImportMedia{Media: m})
	river.AddWorker(workers, &OptimizeVideo720{Media: m})
	river.AddWorker(workers, &MediaSweep{Media: m, Queue: queue})
	return newWorker(pool, workers, m.Log, map[string]river.QueueConfig{QueueMedia: {MaxWorkers: concurrency}})
}

func newWorker(pool *pgxpool.Pool, workers *river.Workers, log *slog.Logger, queues map[string]river.QueueConfig) (*Worker, error) {
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:  log,
		Queues:  queues,
		Workers: workers,
		// Every process lists every periodic job: only the elected leader
		// (any of them) enqueues, and each job's queue says who works it.
		PeriodicJobs: periodicJobs(),
		// Periodic jobs another process works are enqueued here too.
		SkipUnknownJobCheck: true,
	})
	if err != nil {
		return nil, err
	}
	return &Worker{client: client}, nil
}

func periodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(maintenanceEvery),
			func() (river.JobArgs, *river.InsertOpts) { return MaintenanceArgs{}, nil },
			&river.PeriodicJobOpts{ID: "maintenance", RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(mediaSweepEvery),
			func() (river.JobArgs, *river.InsertOpts) { return MediaSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "media_sweep", RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(billingReconcileEvery),
			func() (river.JobArgs, *river.InsertOpts) { return BillingReconcileArgs{}, nil },
			&river.PeriodicJobOpts{ID: "billing_reconcile", RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(otaTickEvery),
			func() (river.JobArgs, *river.InsertOpts) { return OTATickArgs{}, nil },
			&river.PeriodicJobOpts{ID: "ota_tick"}),
	}
}

// Start begins working jobs.
func (w *Worker) Start(ctx context.Context) error { return w.client.Start(ctx) }

// Stop finishes running jobs (bounded by ctx) and stops.
func (w *Worker) Stop(ctx context.Context) error { return w.client.Stop(ctx) }

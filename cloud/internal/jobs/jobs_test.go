package jobs_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/jobs"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestMaintenancePurgesWhatIsNoLongerNeeded(t *testing.T) {
	pool, tenant := testdb.NewPools(t)
	ctx := context.Background()
	s := store.New(pool, tenant)
	for _, q := range []string{
		`INSERT INTO organizations (id, name, slug) VALUES ('org_1', 'Acme', 'acme')`,
		`INSERT INTO organizations (id, name, slug, deleted_at) VALUES
		   ('org_gone', 'Gone', 'gone', now() - interval '31 days'), ('org_grace', 'Grace', 'grace', now() - interval '1 day')`,
		`INSERT INTO users (id, email, password_hash) VALUES ('user_1', 'a@acme.test', 'x')`,
		`INSERT INTO sessions (id, user_id, token_hash, scope, kind, idle_timeout, idle_expires_at, expires_at) VALUES
		   ('ses_old', 'user_1', 'h1', 'account', 'mobile', '1h', now() + interval '1 hour', now() - interval '1 hour'),
		   ('ses_idle', 'user_1', 'h3', 'account', 'mobile', '1h', now() - interval '1 minute', now() + interval '1 hour'),
		   ('ses_live', 'user_1', 'h2', 'account', 'mobile', '1h', now() + interval '1 hour', now() + interval '1 hour')`,
		`INSERT INTO login_challenges (id, token_hash, user_id, purpose, scope, kind, expires_at)
		   VALUES ('c1', 'ch', 'user_1', 'verify', 'account', 'mobile', now() - interval '1 minute')`,
		`INSERT INTO rate_limits (key, window_start) VALUES ('old', now() - interval '2 days'), ('new', now())`,
		`INSERT INTO devices (id, model, status) VALUES ('pi_1', 'pi', 'unassigned')`,
		`INSERT INTO gateway_instances (instance_id, seen_at) VALUES ('gw-dead', now() - interval '2 hours'), ('gw-live', now())`,
		`INSERT INTO device_sessions (device_id, session_id, instance_id) VALUES ('pi_1', 'ses_x', 'gw-dead')`,
		`INSERT INTO device_outbox (device_id, body, expires_at, created_at) VALUES
		   ('pi_1', '{}', now() - interval '2 hours', now() - interval '2 hours'),
		   ('pi_1', '{}', now() + interval '1 minute', now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	m := &jobs.Maintenance{Store: s, Bus: devicebus.New(pool, slog.New(slog.DiscardHandler)), Log: slog.New(slog.DiscardHandler)}
	if err := m.Work(ctx, &river.Job[jobs.MaintenanceArgs]{}); err != nil {
		t.Fatal(err)
	}

	for q, want := range map[string]int{
		`SELECT count(*) FROM sessions`:                                                      1, // the live one
		`SELECT count(*) FROM rate_limits`:                                                   1,
		`SELECT count(*) FROM gateway_instances`:                                             1,
		`SELECT count(*) FROM device_sessions`:                                               0, // went with its dead gateway
		`SELECT count(*) FROM device_outbox`:                                                 1,
		`SELECT count(*) FROM organizations`:                                                 2, // acme, and the one still in its grace period
		`SELECT count(*) FROM login_challenges`:                                              0,
		`SELECT count(*) FROM audit_log WHERE action = 'org.purged' AND org_id = 'org_gone'`: 1,
	} {
		var n int
		if err := pool.QueryRow(ctx, q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%s = %d, want %d", q, n, want)
		}
	}
}

type sent struct {
	mu  sync.Mutex
	got []string
}

func (s *sent) Send(_ context.Context, to string, r mail.Rendered) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = append(s.got, to+": "+r.Subject)
	return nil
}

func (s *sent) list() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.got...)
}

// The worker runs housekeeping on start and sends queued email; email
// queued in a transaction that rolls back is never sent.
func TestWorkerRunsMaintenanceAndSendsMail(t *testing.T) {
	pool, tenant := testdb.NewPools(t)
	s := store.New(pool, tenant)
	outbox := &sent{}
	w, err := jobs.NewWorker(pool, jobs.WorkerDeps{
		Store: s, Bus: devicebus.New(pool, slog.New(slog.DiscardHandler)), Mail: outbox, Log: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	q, err := jobs.NewMailQueue(pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	msg := func(to string) mail.Message {
		return mail.Message{To: to, Template: mail.ResetPassword, Data: map[string]string{"name": "Ada"}}
	}
	if err := s.InTx(ctx, func(tx *store.Store) error { return q.Enqueue(ctx, tx, msg("kept@acme.test")) }); err != nil {
		t.Fatal(err)
	}
	errRollback := errors.New("roll back")
	if err := s.InTx(ctx, func(tx *store.Store) error {
		if err := q.Enqueue(ctx, tx, msg("dropped@acme.test")); err != nil {
			return err
		}
		return errRollback
	}); !errors.Is(err, errRollback) {
		t.Fatal(err)
	}

	if err := w.Start(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		var done int
		if err := pool.QueryRow(ctx,
			`SELECT count(*) FROM river_job WHERE kind = 'maintenance' AND state = 'completed'`).Scan(&done); err != nil {
			t.Fatal(err)
		}
		if done > 0 && len(outbox.list()) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("maintenance %d, sent %v", done, outbox.list())
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := w.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if got := outbox.list(); len(got) != 1 || got[0] != "kept@acme.test: Reset your NEXIQ password" {
		t.Fatalf("sent %v", got)
	}
}

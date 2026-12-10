package devicebus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
)

// heartbeatEvery refreshes the replica's row; device_online allows 90 seconds.
const heartbeatEvery = 30 * time.Second

// maxConcurrentWrites bounds deliveries in flight on one replica, so a burst
// (a publish reaching thousands of screens) cannot exhaust the pool.
const maxConcurrentWrites = 32

// Local is what a gateway replica offers the bus: its own sockets.
type Local interface {
	// WriteLocal writes body to the device's socket on this replica and
	// returns once it is on the wire. Messages of type TypeRelease close the
	// socket instead. It fails if the device has no socket here.
	WriteLocal(deviceID string, body []byte) error
	// Supersede closes the device's socket on this replica if it is older
	// than session sessionID, which connected with epoch (the device's
	// connection counter) elsewhere or here. epoch is -1 when the notice did
	// not say (a replica of the previous release): then any other session
	// is closed.
	Supersede(deviceID, sessionID string, epoch int64)
	// HasSession reports whether the device has a socket on this replica.
	HasSession(deviceID string) bool
	// Sessions returns every socket here, by device id.
	Sessions() map[string]SessionInfo
}

// LiveLocal resolves only the captured socket and enforces expiry at write.
// A gateway without this capability refuses live input during rolling upgrades.
type LiveLocal interface {
	WriteLiveLocal(deviceID, sessionID string, body []byte, expires time.Time) error
}

// SessionInfo identifies one device socket.
type SessionInfo struct {
	ID     string
	Epoch  int64
	BootID string
}

// Gateway is one gateway replica's membership of the bus.
type Gateway struct {
	bus      *Bus
	instance string
	local    Local
	log      *slog.Logger

	listening atomic.Bool
	sem       chan struct{}
	inflight  sync.WaitGroup

	mu      sync.Mutex
	workers map[string]*worker // devices with a delivery loop running
}

// worker is one device's delivery loop. again records a doorbell that rang
// while the loop was busy, so it looks for mail once more before stopping.
type worker struct{ again bool }

// Gateway returns the bus membership of replica instance.
func (b *Bus) Gateway(instance string, local Local) *Gateway {
	return &Gateway{
		bus:      b,
		instance: instance,
		local:    local,
		log:      b.log.With("instance", instance),
		sem:      make(chan struct{}, maxConcurrentWrites),
		workers:  map[string]*worker{},
	}
}

// Start registers the replica. Sessions left by an earlier process with the
// same instance id belong to sockets that no longer exist, so they go.
func (g *Gateway) Start(ctx context.Context) error {
	_, err := g.bus.pool.Exec(ctx,
		`INSERT INTO gateway_instances (instance_id) VALUES ($1)
		 ON CONFLICT (instance_id) DO UPDATE SET started_at = now(), seen_at = now()`, g.instance)
	if err != nil {
		return fmt.Errorf("devicebus: register gateway %s: %w", g.instance, err)
	}
	_, err = g.bus.pool.Exec(ctx, `DELETE FROM device_sessions WHERE instance_id = $1`, g.instance)
	return err
}

// Run heartbeats the replica and listens for messages until ctx is done.
func (g *Gateway) Run(ctx context.Context) {
	go g.heartbeat(ctx)
	backoff := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := g.listen(ctx)
		if ctx.Err() != nil {
			break
		}
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		g.log.Warn("device bus listener lost; reconnecting", "err", err, "in", backoff)
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
		}
		backoff = min(backoff*2, 30*time.Second)
	}
	g.inflight.Wait()
}

// Ready reports whether the replica can receive messages.
func (g *Gateway) Ready(context.Context) error {
	if !g.listening.Load() {
		return errors.New("device bus listener is not connected")
	}
	return nil
}

// Attach records that the device's socket is now session sessionID (the
// device's epoch-th, from boot bootID) on this replica, and tells the
// replica holding any older socket to close it.
func (g *Gateway) Attach(ctx context.Context, deviceID, sessionID string, epoch int64, bootID string) error {
	tx, err := g.bus.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx,
		`INSERT INTO device_sessions (device_id, session_id, instance_id, epoch, boot_id) VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (device_id) DO UPDATE
		   SET session_id = EXCLUDED.session_id, instance_id = EXCLUDED.instance_id, connected_at = now(),
		       epoch = EXCLUDED.epoch, boot_id = EXCLUDED.boot_id`,
		deviceID, sessionID, g.instance, epoch, bootID); err != nil {
		return fmt.Errorf("devicebus: attach %s: %w", deviceID, err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, channelSession, sessionNotice(deviceID, sessionID, epoch)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Detach forgets the session, unless a newer connection already replaced it.
func (g *Gateway) Detach(ctx context.Context, deviceID, sessionID string) error {
	_, err := g.bus.pool.Exec(ctx,
		`DELETE FROM device_sessions WHERE device_id = $1 AND session_id = $2`, deviceID, sessionID)
	return err
}

// Close removes the replica and whatever sessions it still has. Call it last
// on shutdown, after the sockets are closed.
func (g *Gateway) Close(ctx context.Context) error {
	_, err := g.bus.pool.Exec(ctx, `DELETE FROM gateway_instances WHERE instance_id = $1`, g.instance)
	return err
}

func (g *Gateway) heartbeat(ctx context.Context) {
	t := time.NewTicker(heartbeatEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		tag, err := g.bus.pool.Exec(ctx,
			`UPDATE gateway_instances SET seen_at = now() WHERE instance_id = $1`, g.instance)
		if err != nil {
			g.log.Warn("gateway heartbeat failed", "err", err)
			continue
		}
		if tag.RowsAffected() == 0 {
			// We were presumed dead (a long outage) and reaped, sessions and
			// all: register again and re-attach the sockets still open.
			g.log.Warn("gateway registration was lost; re-registering")
			if err := g.Start(ctx); err != nil {
				g.log.Error("re-register gateway", "err", err)
				continue
			}
			for deviceID, si := range g.local.Sessions() {
				if err := g.Attach(ctx, deviceID, si.ID, si.Epoch, si.BootID); err != nil {
					g.log.Warn("re-attach device", "device_id", deviceID, "err", err)
				}
			}
		}
	}
}

// listen holds one connection in LISTEN until it fails or ctx ends.
func (g *Gateway) listen(ctx context.Context) error {
	pc, err := g.bus.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	conn := pc.Hijack() // LISTEN state must not return to the pool
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	for _, ch := range []string{channelOutbox, channelSession} {
		if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{ch}.Sanitize()); err != nil {
			return err
		}
	}
	g.listening.Store(true)
	defer g.listening.Store(false)

	// Messages sent while nobody listened are still waiting.
	g.sweep(ctx)

	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		switch n.Channel {
		case channelOutbox:
			deviceID, _, ok := parseOutboxNotice(n.Payload)
			if !ok {
				continue
			}
			if !g.local.HasSession(deviceID) {
				continue // another replica holds this device
			}
			g.ring(ctx, deviceID)
		case channelSession:
			if deviceID, sessionID, epoch, ok := parseSessionNotice(n.Payload); ok {
				g.local.Supersede(deviceID, sessionID, epoch)
			}
		}
	}
}

// sweep delivers messages queued for this replica's devices while nobody
// was listening.
func (g *Gateway) sweep(ctx context.Context) {
	sessions := g.local.Sessions()
	if len(sessions) == 0 {
		return
	}
	ids := make([]string, 0, len(sessions))
	for id := range sessions {
		ids = append(ids, id)
	}
	rows, err := g.bus.pool.Query(ctx,
		`SELECT DISTINCT device_id FROM device_outbox
		 WHERE claimed_at IS NULL AND expires_at > now() AND device_id = ANY($1)`, ids)
	if err != nil {
		g.log.Warn("device bus sweep failed", "err", err)
		return
	}
	pending, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		g.log.Warn("device bus sweep failed", "err", err)
		return
	}
	for _, deviceID := range pending {
		g.ring(ctx, deviceID)
	}
}

// ring starts the device's delivery loop, or asks the running one to look
// again. One loop per device keeps its messages in the order they were sent:
// content pushes must never overtake each other.
func (g *Gateway) ring(ctx context.Context, deviceID string) {
	g.mu.Lock()
	if w, ok := g.workers[deviceID]; ok {
		w.again = true
		g.mu.Unlock()
		return
	}
	w := &worker{}
	g.workers[deviceID] = w
	g.mu.Unlock()

	g.inflight.Add(1)
	go func() {
		defer g.inflight.Done()
		g.deliverAll(context.WithoutCancel(ctx), deviceID, w)
	}()
}

func (g *Gateway) deliverAll(ctx context.Context, deviceID string, w *worker) {
	for {
		g.sem <- struct{}{}
		more := g.deliverNext(ctx, deviceID)
		<-g.sem
		if more {
			continue
		}
		g.mu.Lock()
		if !w.again {
			delete(g.workers, deviceID)
			g.mu.Unlock()
			return
		}
		w.again = false
		g.mu.Unlock()
	}
}

// deliverNext claims the device's oldest pending message, writes it and
// records the outcome. It reports whether there was a message.
func (g *Gateway) deliverNext(ctx context.Context, deviceID string) bool {
	var id int64
	var body []byte
	var sessionID *string
	var expires time.Time
	err := g.bus.pool.QueryRow(ctx,
		`UPDATE device_outbox SET claimed_at = now(), claimed_by = $2
		 WHERE id = (
		   SELECT id FROM device_outbox
		   WHERE device_id = $1 AND claimed_at IS NULL AND expires_at > now()
           AND (session_id IS NULL OR session_id = (SELECT session_id FROM device_sessions WHERE device_id = $1 AND instance_id = $2))
		   ORDER BY id LIMIT 1
		   FOR UPDATE SKIP LOCKED)
		 RETURNING id, body, session_id, expires_at`, deviceID, g.instance).Scan(&id, &body, &sessionID, &expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	}
	if err != nil {
		g.log.Warn("claim device message", "device_id", deviceID, "err", err)
		return false
	}
	record := `UPDATE device_outbox SET delivered_at = now() WHERE id = $1`
	var writeErr error
	if sessionID != nil {
		if live, ok := g.local.(LiveLocal); ok {
			writeErr = live.WriteLiveLocal(deviceID, *sessionID, body, expires)
		} else {
			writeErr = ErrOffline
		}
	} else {
		writeErr = g.local.WriteLocal(deviceID, body)
	}
	if writeErr != nil {
		record = `UPDATE device_outbox SET failed_at = now() WHERE id = $1`
		g.log.Info("device message not delivered", "device_id", deviceID, "id", id, "err", writeErr)
	}
	if _, err := g.bus.pool.Exec(ctx, record, id); err != nil {
		g.log.Warn("record device message outcome", "id", id, "err", err)
	}
	return true
}

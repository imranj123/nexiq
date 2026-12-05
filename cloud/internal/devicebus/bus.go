// Package devicebus delivers messages to devices across processes.
//
// The API and the device gateway run as separate processes, and a device's
// socket lives on one gateway replica. A sender writes the message to the
// device_outbox table and rings a NOTIFY doorbell; the replica holding the
// socket claims the row, writes the message and records the outcome, which a
// sender that asked to wait reads back. Presence (device_sessions plus a
// heartbeat per replica in gateway_instances) decides whether a device is
// online, so messages are never queued for a device that is not.
package devicebus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexiq/signage/protocol/devicewire"
)

const (
	channelOutbox  = "nexiq_device_outbox"
	channelSession = "nexiq_device_session"

	// messageTTL bounds how long an undelivered message may still arrive.
	messageTTL = 30 * time.Second
	// DeliverTimeout is the default wait for a gateway to write.
	DeliverTimeout = 5 * time.Second
	// writeGrace covers a write that a gateway claimed just before the
	// sender gave up: the socket write itself is bounded by this.
	writeGrace = 12 * time.Second
)

// Types reserved for the bus: the replica holding the socket acts on them
// instead of writing them. TypeRelease tells the device it was released and
// closes its socket; TypeCommands has the session take the device's queued
// commands (device_commands is the truth, the message only a nudge).
const (
	TypeRelease  = "_release"
	TypeCommands = "_commands"
)

// ErrOffline means the device has no live socket, or the message was not
// delivered to it and never will be.
var ErrOffline = errors.New("devicebus: device offline")

// Bus is the sending side, used by the API.
type Bus struct {
	pool *pgxpool.Pool
	log  *slog.Logger

	// DeliverTimeout is how long Deliver waits for a gateway to write.
	DeliverTimeout time.Duration
}

// New returns a Bus over pool.
func New(pool *pgxpool.Pool, log *slog.Logger) *Bus {
	return &Bus{pool: pool, log: log, DeliverTimeout: DeliverTimeout}
}

// Online reports whether the device holds a socket on a live gateway replica.
func (b *Bus) Online(ctx context.Context, deviceID string) (bool, error) {
	var online bool
	err := b.pool.QueryRow(ctx, `SELECT device_online($1)`, deviceID).Scan(&online)
	return online, err
}

// Send queues a message for a device without waiting for it. It suits content
// pushes: a device that misses one is sent its current content when it next
// connects. ErrOffline means nothing was queued.
func (b *Bus) Send(ctx context.Context, deviceID, typ string, payload any) error {
	_, err := b.enqueue(ctx, deviceID, typ, payload)
	return err
}

// Release asks the replica holding the device's socket to close it, telling
// the device its credential is no longer valid.
func (b *Bus) Release(ctx context.Context, deviceID string) error {
	err := b.Send(ctx, deviceID, TypeRelease, nil)
	if errors.Is(err, ErrOffline) {
		return nil // nothing to close
	}
	return err
}

// Deliver sends a message and waits until a gateway has written it to the
// device's socket. On ErrOffline the message was not delivered, and it will
// not arrive later either.
func (b *Bus) Deliver(ctx context.Context, deviceID, typ string, payload any) error {
	id, err := b.enqueue(ctx, deviceID, typ, payload)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(b.DeliverTimeout)
	wait := 5 * time.Millisecond
	for {
		var claimed, delivered, failed, expired bool
		err := b.pool.QueryRow(ctx,
			`SELECT claimed_at IS NOT NULL, delivered_at IS NOT NULL, failed_at IS NOT NULL, expires_at <= now()
			 FROM device_outbox WHERE id = $1`, id).Scan(&claimed, &delivered, &failed, &expired)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrOffline
		case err != nil:
			return err
		case delivered:
			return nil
		case failed || expired:
			return ErrOffline
		}

		now := time.Now()
		if now.After(deadline) {
			if !claimed {
				// Withdraw it, so it can never arrive after we said it failed.
				tag, err := b.pool.Exec(context.WithoutCancel(ctx),
					`UPDATE device_outbox SET expires_at = now() WHERE id = $1 AND claimed_at IS NULL`, id)
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 1 {
					return ErrOffline
				}
				continue // a gateway claimed it just now: read the outcome
			}
			if now.After(deadline.Add(writeGrace)) {
				// The replica that claimed it vanished mid-write.
				b.log.WarnContext(ctx, "device message outcome unknown", "device_id", deviceID, "type", typ)
				return ErrOffline
			}
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
		wait = min(wait*2, 100*time.Millisecond)
	}
}

// enqueue writes the message for a device that is online and rings the
// doorbell, in one statement. It returns ErrOffline if nothing was queued.
func (b *Bus) enqueue(ctx context.Context, deviceID, typ string, payload any) (int64, error) {
	body, err := devicewire.Encode(typ, payload)
	if err != nil {
		return 0, fmt.Errorf("devicebus: encode %s: %w", typ, err)
	}
	var id *int64
	if command, ok := payload.(devicewire.Command); typ == devicewire.TypeCommand && ok && command.Name == devicewire.CommandKey {
		err = b.pool.QueryRow(ctx, `SELECT device_outbox_send_live($1, $2, $3)`, deviceID, body, command.ExpiresAt).Scan(&id)
	} else {
		err = b.pool.QueryRow(ctx, `SELECT device_outbox_send($1, $2, make_interval(secs => $3))`, deviceID, body, messageTTL.Seconds()).Scan(&id)
	}
	if err != nil {
		return 0, fmt.Errorf("devicebus: queue %s for %s: %w", typ, deviceID, err)
	}
	if id == nil {
		return 0, ErrOffline
	}
	return *id, nil
}

func parseNotice(payload string) (deviceID, rest string, ok bool) {
	for i := len(payload) - 1; i >= 0; i-- {
		if payload[i] == ' ' {
			return payload[:i], payload[i+1:], i > 0 && i < len(payload)-1
		}
	}
	return "", "", false
}

// sessionNotice announces a device's new session: "<device> <session>#<epoch>".
// The epoch rides with the session id so a replica of the previous release,
// which compares ids only, still reads the device's id.
func sessionNotice(deviceID, sessionID string, epoch int64) string {
	return deviceID + " " + sessionID + "#" + strconv.FormatInt(epoch, 10)
}

// parseSessionNotice reads sessionNotice, or the older "<device> <session>"
// (epoch -1).
func parseSessionNotice(payload string) (deviceID, sessionID string, epoch int64, ok bool) {
	deviceID, rest, ok := parseNotice(payload)
	if !ok {
		return "", "", 0, false
	}
	id, n, found := strings.Cut(rest, "#")
	if !found {
		return deviceID, rest, -1, true
	}
	e, err := strconv.ParseInt(n, 10, 64)
	if err != nil || id == "" {
		return "", "", 0, false
	}
	return deviceID, id, e, true
}

func parseOutboxNotice(payload string) (deviceID string, id int64, ok bool) {
	deviceID, rest, ok := parseNotice(payload)
	if !ok {
		return "", 0, false
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	return deviceID, id, err == nil
}

// Purge deletes delivery records older than keep, and gateway replicas that
// have not heartbeated for keep (with their sessions, by cascade). Run it
// from the worker.
func (b *Bus) Purge(ctx context.Context, keep time.Duration) (messages, gateways int64, err error) {
	tag, err := b.pool.Exec(ctx,
		`DELETE FROM device_outbox WHERE created_at < now() - make_interval(secs => $1)`, keep.Seconds())
	if err != nil {
		return 0, 0, err
	}
	messages = tag.RowsAffected()
	tag, err = b.pool.Exec(ctx,
		`DELETE FROM gateway_instances WHERE seen_at < now() - make_interval(secs => $1)`, keep.Seconds())
	if err != nil {
		return messages, 0, err
	}
	return messages, tag.RowsAffected(), nil
}

# Devices and Inventory Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move the device fleet onto PostgreSQL with a real lifecycle — master admins register hardware into a company-wide inventory and assign it to organizations; org users claim and manage only their own devices.

**Architecture:** A `devices` table carries the whole lifecycle (`unassigned → shipped → pairing → active → retired`) with a nullable `org_id` that is empty while a device sits in inventory. Store methods split by audience: master-admin inventory operations, org-scoped operations that always filter by `org_id`, and gateway operations the device WebSocket calls. The WebSocket hub moves off the in-memory store onto Postgres, so a device that connects, pairs, and is claimed survives a restart.

**Tech Stack:** Go 1.27 (`github.com/nexiq/signage/cloud`), PostgreSQL 16, `github.com/jackc/pgx/v5`, `github.com/pressly/goose/v3`.

**Spec:** `docs/superpowers/specs/2026-09-22-multi-tenant-admin-platform-design.md`

**Predecessor:** `docs/superpowers/plans/2026-09-22-postgres-auth-tenancy-core.md` (complete — provides `store.Store`, `httpmw.Authenticate`, `auth.HashToken`, `ids.New`, `testdb.New`).

## Global Constraints

- Module path is `github.com/nexiq/signage/cloud`. New packages live under `cloud/internal/`.
- Primary keys are prefixed TEXT ids: `<prefix>_<12 lowercase hex chars>` via `ids.New`. Devices keep the ids the hardware reports (e.g. `nexiq_demo_1`), so `RegisterUnclaimed` and `UpsertPendingDevice` must accept an externally supplied id rather than minting one.
- Device statuses are exactly: `unassigned`, `shipped`, `pairing`, `active`, `retired`. Enforced by a DB CHECK.
- A device in inventory has `org_id IS NULL`. Assigning sets `org_id`; unassigning clears it and returns the device to `unassigned`.
- Device tokens follow the session-token rule: only `auth.HashToken` of the token is stored. The raw token is returned once, at claim.
- The gateway's provisional `bootstrap:<device_id>` token must keep working — an unprovisioned Pi uses it to connect before it has a real token.
- Tenant rule, unchanged: org-scoped store methods take an `orgID` and filter on it. A master admin passes `""` to skip the filter. Never trust an id from the URL without the org filter.
- Tests needing Postgres fail loudly (never skip) when `NEXIQ_TEST_DATABASE_URL` is unset.
- Run commands with `export PATH="$PATH:/c/Program Files/Go/bin"` and `export NEXIQ_TEST_DATABASE_URL=postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable` (Go was installed after the shell's environment was captured).

## File Structure

| Path | Responsibility |
|------|----------------|
| `cloud/internal/db/migrations/00002_devices.sql` | devices table, status CHECK, indexes |
| `cloud/internal/store/device.go` | device types + org-scoped queries |
| `cloud/internal/store/device_inventory.go` | master-admin registration and assignment |
| `cloud/internal/store/device_gateway.go` | operations the WebSocket hub calls |
| `cloud/internal/httpmw/auth.go` | *(modify)* add `RequireMasterAdmin` |
| `cloud/internal/api/devices.go` | org-scoped device endpoints |
| `cloud/internal/api/inventory.go` | master-admin inventory endpoints |
| `cloud/internal/gateway/hub.go` | *(modify)* use the Postgres store |
| `cloud/cmd/server/main.go` | *(modify)* mount the new routes, build the hub on Postgres |

**Route map.** Go's `ServeMux` prefers the longest matching pattern, so these win over the legacy `/v1/` catch-all:

| Method | Path | Audience |
|---|---|---|
| GET | `/v1/devices` | org (list own fleet) |
| POST | `/v1/devices/claim` | org (pairing-code claim) |
| GET / PATCH / DELETE | `/v1/devices/{id}` | org (tenant-checked) |
| POST | `/v1/inventory/devices` | master admin (register) |
| GET | `/v1/inventory/devices` | master admin (list all, `?status=`) |
| POST | `/v1/inventory/devices/{id}/assign` | master admin |

---

### Task 1: Devices migration

**Files:**
- Create: `cloud/internal/db/migrations/00002_devices.sql`
- Test: `cloud/internal/db/devices_migration_test.go`

**Interfaces:**
- Consumes: `testdb.New` (predecessor plan).
- Produces: the `devices` table.

- [ ] **Step 1: Write the migration**

Create `cloud/internal/db/migrations/00002_devices.sql`:

```sql
-- +goose Up
CREATE TABLE devices (
    id                TEXT PRIMARY KEY,
    org_id            TEXT REFERENCES organizations(id) ON DELETE SET NULL,
    workspace_id      TEXT REFERENCES workspaces(id) ON DELETE SET NULL,
    serial            TEXT NOT NULL DEFAULT '',
    model             TEXT NOT NULL DEFAULT '',
    name              TEXT NOT NULL DEFAULT 'New Display',
    status            TEXT NOT NULL DEFAULT 'unassigned'
                      CHECK (status IN ('unassigned', 'shipped', 'pairing', 'active', 'retired')),
    pairing_code      TEXT,
    device_token_hash TEXT,
    group_id          TEXT,
    playlist_id       TEXT,
    layout_id         TEXT,
    tags              TEXT[] NOT NULL DEFAULT '{}',
    capabilities      TEXT[] NOT NULL DEFAULT '{}',
    telemetry         JSONB NOT NULL DEFAULT '{}'::jsonb,
    online            BOOLEAN NOT NULL DEFAULT false,
    last_seen         TIMESTAMPTZ,
    registered_by     TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX devices_org_id_idx ON devices (org_id);
CREATE INDEX devices_status_idx ON devices (status);
CREATE UNIQUE INDEX devices_pairing_code_idx ON devices (pairing_code) WHERE pairing_code IS NOT NULL;

-- +goose Down
DROP TABLE devices;
```

A device outlives the organization it was assigned to: deleting an org clears
`org_id` rather than destroying the hardware record. The partial unique index
lets many devices hold NULL while an active pairing code stays unique.

- [ ] **Step 2: Write the schema test**

Create `cloud/internal/db/devices_migration_test.go`:

```go
package db_test

import (
	"context"
	"testing"

	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestDevicesTableExists(t *testing.T) {
	pool := testdb.New(t)

	var exists bool
	err := pool.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM information_schema.tables
		                WHERE table_schema = 'public' AND table_name = 'devices')`).Scan(&exists)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if !exists {
		t.Fatal("devices table was not created by migrations")
	}
}

func TestDeviceStatusIsConstrained(t *testing.T) {
	pool := testdb.New(t)

	_, err := pool.Exec(context.Background(),
		`INSERT INTO devices (id, status) VALUES ('dev_1', 'banana')`)
	if err == nil {
		t.Fatal("expected CHECK violation: banana is not a device status")
	}
}

func TestDeviceMayHaveNoOrg(t *testing.T) {
	pool := testdb.New(t)

	if _, err := pool.Exec(context.Background(),
		`INSERT INTO devices (id, status) VALUES ('dev_1', 'unassigned')`); err != nil {
		t.Fatalf("an unassigned device must be allowed to have no org: %v", err)
	}
}

func TestDeletingOrgReturnsDeviceToInventory(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	mustExec(t, pool, `INSERT INTO organizations (id, name, slug) VALUES ('org_1', 'Acme', 'acme')`)
	mustExec(t, pool, `INSERT INTO devices (id, org_id, status) VALUES ('dev_1', 'org_1', 'active')`)
	mustExec(t, pool, `DELETE FROM organizations WHERE id = 'org_1'`)

	var orgID *string
	err := pool.QueryRow(ctx, `SELECT org_id FROM devices WHERE id = 'dev_1'`).Scan(&orgID)
	if err != nil {
		t.Fatalf("device row should survive its org: %v", err)
	}
	if orgID != nil {
		t.Fatalf("org_id = %q, want NULL after the org was deleted", *orgID)
	}
}

func TestPairingCodeIsUniqueWhenSet(t *testing.T) {
	pool := testdb.New(t)

	mustExec(t, pool, `INSERT INTO devices (id, pairing_code) VALUES ('dev_1', '123456')`)
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO devices (id, pairing_code) VALUES ('dev_2', '123456')`); err == nil {
		t.Fatal("expected unique violation on an in-use pairing code")
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO devices (id, pairing_code) VALUES ('dev_3', NULL)`); err != nil {
		t.Fatalf("many devices must be allowed to have no pairing code: %v", err)
	}
}
```

`mustExec` already exists in `cloud/internal/db/migrate_test.go`, same package.

- [ ] **Step 3: Run the tests**

Run: `cd cloud && go test ./internal/db/ -v -count=1`

Expected: PASS — the five earlier schema tests plus these five.

- [ ] **Step 4: Commit**

```bash
git add cloud/internal/db/migrations/00002_devices.sql cloud/internal/db/devices_migration_test.go
git commit -m "feat(cloud): add devices table with lifecycle status"
```

---

### Task 2: Device store — type, inventory, and org-scoped queries

Inventory and org-scoped queries share the `Device` type, the column list, and
the `scanDevice` helper, and each one's tests need the other's constructors to
set up fixtures. They are one deliverable.

**Files:**
- Create: `cloud/internal/store/device.go`
- Create: `cloud/internal/store/device_inventory.go`
- Test: `cloud/internal/store/device_test.go`
- Test: `cloud/internal/store/device_inventory_test.go`

**Interfaces:**
- Consumes: `store.Store`, `store.ErrNotFound`, `ids.New`, `rowScanner` (declared in `user.go`).
- Produces:
  - `store.Device` struct (fields listed in Step 3).
  - Status constants `store.DeviceUnassigned`, `DeviceShipped`, `DevicePairing`, `DeviceActive`, `DeviceRetired`.
  - `(*Store).ListDevices(ctx, orgID string) ([]*Device, error)`.
  - `(*Store).DeviceByID(ctx, orgID, id string) (*Device, error)` — `orgID == ""` skips the tenant filter (master admin).
  - `(*Store).UpdateDevice(ctx, orgID, id string, name, workspaceID, playlistID *string) (*Device, error)`.
  - `(*Store).UnassignDevice(ctx, orgID, id string) error`.
  - `(*Store).RegisterDevice(ctx, serial, model, registeredBy string) (*Device, error)` — pass `""` for `registeredBy` when no user is recorded.
  - `(*Store).ListInventory(ctx, status string) ([]*Device, error)` — `""` lists every device.
  - `(*Store).AssignDevice(ctx, deviceID, orgID, workspaceID string, ship bool) (*Device, error)` — `ship` true parks the device at `shipped` for a pairing-code claim; false binds it `active` immediately.

- [ ] **Step 1: Write the failing test**

Create `cloud/internal/store/device_test.go`:

```go
package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

// twoOrgs returns a store with Acme and Globex, each owning one active device.
func twoOrgs(t *testing.T) (*store.Store, *store.Organization, *store.Organization) {
	t.Helper()
	ctx := context.Background()
	s := store.New(testdb.New(t))

	acme, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg acme: %v", err)
	}
	globex, err := s.CreateOrg(ctx, "Globex", "globex")
	if err != nil {
		t.Fatalf("CreateOrg globex: %v", err)
	}

	for _, spec := range []struct{ org, serial string }{
		{acme.ID, "SN-ACME-1"},
		{globex.ID, "SN-GLOBEX-1"},
	} {
		d, err := s.RegisterDevice(ctx, spec.serial, "raspberry-pi-4", "")
		if err != nil {
			t.Fatalf("RegisterDevice %s: %v", spec.serial, err)
		}
		if _, err := s.AssignDevice(ctx, d.ID, spec.org, "", false); err != nil {
			t.Fatalf("AssignDevice %s: %v", spec.serial, err)
		}
	}
	return s, acme, globex
}

func TestListDevicesReturnsOnlyOwnOrg(t *testing.T) {
	s, acme, _ := twoOrgs(t)

	got, err := s.ListDevices(context.Background(), acme.ID)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if len(got) != 1 || got[0].Serial != "SN-ACME-1" {
		t.Fatalf("ListDevices(acme) = %+v, want only SN-ACME-1", got)
	}
}

func TestDeviceByIDRefusesAnotherOrgsDevice(t *testing.T) {
	s, acme, globex := twoOrgs(t)
	ctx := context.Background()

	globexDevices, err := s.ListDevices(ctx, globex.ID)
	if err != nil {
		t.Fatalf("ListDevices globex: %v", err)
	}
	victim := globexDevices[0]

	if _, err := s.DeviceByID(ctx, acme.ID, victim.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("acme reading a globex device: error = %v, want ErrNotFound", err)
	}
}

func TestDeviceByIDWithEmptyOrgSeesEverything(t *testing.T) {
	s, _, globex := twoOrgs(t)
	ctx := context.Background()

	globexDevices, err := s.ListDevices(ctx, globex.ID)
	if err != nil {
		t.Fatalf("ListDevices globex: %v", err)
	}

	got, err := s.DeviceByID(ctx, "", globexDevices[0].ID)
	if err != nil {
		t.Fatalf("master admin lookup: %v", err)
	}
	if got.Serial != "SN-GLOBEX-1" {
		t.Fatalf("DeviceByID master = %+v, want SN-GLOBEX-1", got)
	}
}

func TestUpdateDeviceRenamesOwnDevice(t *testing.T) {
	s, acme, _ := twoOrgs(t)
	ctx := context.Background()

	devices, err := s.ListDevices(ctx, acme.ID)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	name := "Lobby Left"

	got, err := s.UpdateDevice(ctx, acme.ID, devices[0].ID, &name, nil, nil)
	if err != nil {
		t.Fatalf("UpdateDevice: %v", err)
	}
	if got.Name != "Lobby Left" {
		t.Fatalf("name = %q, want Lobby Left", got.Name)
	}
}

func TestUpdateDeviceRefusesAnotherOrgsDevice(t *testing.T) {
	s, acme, globex := twoOrgs(t)
	ctx := context.Background()

	globexDevices, err := s.ListDevices(ctx, globex.ID)
	if err != nil {
		t.Fatalf("ListDevices globex: %v", err)
	}
	name := "Stolen"

	_, err = s.UpdateDevice(ctx, acme.ID, globexDevices[0].ID, &name, nil, nil)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-org rename: error = %v, want ErrNotFound", err)
	}

	// And the device must be untouched.
	after, err := s.DeviceByID(ctx, globex.ID, globexDevices[0].ID)
	if err != nil {
		t.Fatalf("DeviceByID: %v", err)
	}
	if after.Name == "Stolen" {
		t.Fatal("a cross-org update modified the row anyway")
	}
}

func TestUnassignDeviceReturnsItToInventory(t *testing.T) {
	s, acme, _ := twoOrgs(t)
	ctx := context.Background()

	devices, err := s.ListDevices(ctx, acme.ID)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if err := s.UnassignDevice(ctx, acme.ID, devices[0].ID); err != nil {
		t.Fatalf("UnassignDevice: %v", err)
	}

	back, err := s.DeviceByID(ctx, "", devices[0].ID)
	if err != nil {
		t.Fatalf("DeviceByID master: %v", err)
	}
	if back.OrgID != "" || back.Status != store.DeviceUnassigned {
		t.Fatalf("after unassign: org=%q status=%q, want empty org and unassigned", back.OrgID, back.Status)
	}
}
```

- [ ] **Step 2: Run it to verify it fails**

Run: `cd cloud && go test ./internal/store/ -run Device -count=1`

Expected: FAIL — `s.RegisterDevice undefined`, `s.ListDevices undefined`.

- [ ] **Step 3: Implement the type and org-scoped queries**

Create `cloud/internal/store/device.go`:

```go
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Device lifecycle statuses.
const (
	DeviceUnassigned = "unassigned"
	DeviceShipped    = "shipped"
	DevicePairing    = "pairing"
	DeviceActive     = "active"
	DeviceRetired    = "retired"
)

// Device is one screen. OrgID is empty while the device sits in inventory.
type Device struct {
	ID           string         `json:"id"`
	OrgID        string         `json:"org_id,omitempty"`
	WorkspaceID  string         `json:"workspace_id,omitempty"`
	Serial       string         `json:"serial"`
	Model        string         `json:"model"`
	Name         string         `json:"name"`
	Status       string         `json:"status"`
	PairingCode  string         `json:"pairing_code,omitempty"`
	GroupID      string         `json:"group_id,omitempty"`
	PlaylistID   string         `json:"playlist_id,omitempty"`
	LayoutID     string         `json:"layout_id,omitempty"`
	Tags         []string       `json:"tags"`
	Capabilities []string       `json:"capabilities"`
	Telemetry    map[string]any `json:"telemetry"`
	Online       bool           `json:"online"`
	LastSeen     *time.Time     `json:"last_seen,omitempty"`
	RegisteredBy string         `json:"registered_by,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
}

// deviceColumns is the column list every device query selects, in scan order.
const deviceColumns = `id, org_id, workspace_id, serial, model, name, status,
	pairing_code, group_id, playlist_id, layout_id, tags, capabilities,
	telemetry, online, last_seen, registered_by, created_at`

func scanDevice(row rowScanner) (*Device, error) {
	d := &Device{}
	var orgID, workspaceID, pairingCode, groupID, playlistID, layoutID, registeredBy *string
	err := row.Scan(&d.ID, &orgID, &workspaceID, &d.Serial, &d.Model, &d.Name, &d.Status,
		&pairingCode, &groupID, &playlistID, &layoutID, &d.Tags, &d.Capabilities,
		&d.Telemetry, &d.Online, &d.LastSeen, &registeredBy, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	for dst, src := range map[*string]*string{
		&d.OrgID:        orgID,
		&d.WorkspaceID:  workspaceID,
		&d.PairingCode:  pairingCode,
		&d.GroupID:      groupID,
		&d.PlaylistID:   playlistID,
		&d.LayoutID:     layoutID,
		&d.RegisteredBy: registeredBy,
	} {
		if src != nil {
			*dst = *src
		}
	}
	return d, nil
}

// ListDevices returns the devices of exactly one organization.
func (s *Store) ListDevices(ctx context.Context, orgID string) ([]*Device, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE org_id = $1 ORDER BY name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DeviceByID looks one device up. A non-empty orgID restricts the lookup to
// that organization; an empty orgID is a master-admin lookup across all orgs.
func (s *Store) DeviceByID(ctx context.Context, orgID, id string) (*Device, error) {
	if orgID == "" {
		return scanDevice(s.pool.QueryRow(ctx,
			`SELECT `+deviceColumns+` FROM devices WHERE id = $1`, id))
	}
	return scanDevice(s.pool.QueryRow(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE id = $1 AND org_id = $2`, id, orgID))
}

// UpdateDevice changes the fields an org operator may edit. Nil means unchanged.
// The org filter is part of the UPDATE, so a cross-org write changes nothing.
func (s *Store) UpdateDevice(ctx context.Context, orgID, id string, name, workspaceID, playlistID *string) (*Device, error) {
	return scanDevice(s.pool.QueryRow(ctx,
		`UPDATE devices SET
		   name         = COALESCE($3::text, name),
		   workspace_id = COALESCE($4::text, workspace_id),
		   playlist_id  = COALESCE($5::text, playlist_id)
		 WHERE id = $1 AND org_id = $2
		 RETURNING `+deviceColumns,
		id, orgID, name, workspaceID, playlistID))
}

// UnassignDevice releases a device from its organization and returns it to
// inventory, clearing the credentials the org's copy was using.
func (s *Store) UnassignDevice(ctx context.Context, orgID, id string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE devices SET
		   org_id = NULL, workspace_id = NULL, group_id = NULL,
		   playlist_id = NULL, layout_id = NULL,
		   device_token_hash = NULL, pairing_code = NULL,
		   status = $3
		 WHERE id = $1 AND org_id = $2`,
		id, orgID, DeviceUnassigned)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
```

- [ ] **Step 4: Write the inventory test**

Create `cloud/internal/store/device_inventory_test.go`:

```go
package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestRegisterDeviceEntersInventoryUnassigned(t *testing.T) {
	s := store.New(testdb.New(t))

	d, err := s.RegisterDevice(context.Background(), "SN-1", "raspberry-pi-4", "")
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}
	if d.Status != store.DeviceUnassigned {
		t.Fatalf("status = %q, want unassigned", d.Status)
	}
	if d.OrgID != "" {
		t.Fatalf("org_id = %q, want empty for fresh stock", d.OrgID)
	}
	if d.Serial != "SN-1" || d.Model != "raspberry-pi-4" {
		t.Fatalf("RegisterDevice returned %+v", d)
	}
}

func TestListInventoryFiltersByStatus(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	free, err := s.RegisterDevice(ctx, "SN-FREE", "pi", "")
	if err != nil {
		t.Fatalf("RegisterDevice free: %v", err)
	}
	taken, err := s.RegisterDevice(ctx, "SN-TAKEN", "pi", "")
	if err != nil {
		t.Fatalf("RegisterDevice taken: %v", err)
	}
	if _, err := s.AssignDevice(ctx, taken.ID, org.ID, "", false); err != nil {
		t.Fatalf("AssignDevice: %v", err)
	}

	all, err := s.ListInventory(ctx, "")
	if err != nil {
		t.Fatalf("ListInventory all: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("ListInventory(all) returned %d devices, want 2", len(all))
	}

	unassigned, err := s.ListInventory(ctx, store.DeviceUnassigned)
	if err != nil {
		t.Fatalf("ListInventory unassigned: %v", err)
	}
	if len(unassigned) != 1 || unassigned[0].ID != free.ID {
		t.Fatalf("ListInventory(unassigned) = %+v, want only %s", unassigned, free.ID)
	}
}

func TestAssignDeviceDirectlyActivatesIt(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	ws, err := s.CreateWorkspace(ctx, org.ID, "Lobby")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	d, err := s.RegisterDevice(ctx, "SN-1", "pi", "")
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}

	got, err := s.AssignDevice(ctx, d.ID, org.ID, ws.ID, false)
	if err != nil {
		t.Fatalf("AssignDevice: %v", err)
	}
	if got.OrgID != org.ID || got.WorkspaceID != ws.ID {
		t.Fatalf("assigned device = %+v, want org %s workspace %s", got, org.ID, ws.ID)
	}
	if got.Status != store.DeviceActive {
		t.Fatalf("status = %q, want active for a direct assignment", got.Status)
	}
}

func TestAssignDeviceForShippingWaitsToBeClaimed(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	d, err := s.RegisterDevice(ctx, "SN-1", "pi", "")
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}

	got, err := s.AssignDevice(ctx, d.ID, org.ID, "", true)
	if err != nil {
		t.Fatalf("AssignDevice: %v", err)
	}
	if got.Status != store.DeviceShipped {
		t.Fatalf("status = %q, want shipped", got.Status)
	}
	if got.OrgID != org.ID {
		t.Fatalf("org_id = %q, want %s", got.OrgID, org.ID)
	}
}

func TestAssignUnknownDeviceIsNotFound(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	if _, err := s.AssignDevice(ctx, "dev_nope", org.ID, "", false); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}
```

- [ ] **Step 5: Implement inventory operations**

Create `cloud/internal/store/device_inventory.go`:

```go
package store

import (
	"context"

	"github.com/nexiq/signage/cloud/internal/ids"
)

// RegisterDevice records a new unit of hardware in the company-wide inventory.
// It belongs to no organization until it is assigned.
func (s *Store) RegisterDevice(ctx context.Context, serial, model, registeredBy string) (*Device, error) {
	var by *string
	if registeredBy != "" {
		by = &registeredBy
	}
	return scanDevice(s.pool.QueryRow(ctx,
		`INSERT INTO devices (id, serial, model, status, registered_by)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING `+deviceColumns,
		ids.New("dev"), serial, model, DeviceUnassigned, by))
}

// ListInventory returns every device across every organization. A non-empty
// status narrows the list to that lifecycle stage.
func (s *Store) ListInventory(ctx context.Context, status string) ([]*Device, error) {
	sql := `SELECT ` + deviceColumns + ` FROM devices`
	args := []any{}
	if status != "" {
		sql += ` WHERE status = $1`
		args = append(args, status)
	}
	sql += ` ORDER BY created_at DESC`

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// AssignDevice hands a device to an organization. With ship set the device is
// parked at "shipped" and completes the pairing-code claim in the field; with
// ship false it is bound and active straight away.
func (s *Store) AssignDevice(ctx context.Context, deviceID, orgID, workspaceID string, ship bool) (*Device, error) {
	status := DeviceActive
	if ship {
		status = DeviceShipped
	}
	var ws *string
	if workspaceID != "" {
		ws = &workspaceID
	}
	return scanDevice(s.pool.QueryRow(ctx,
		`UPDATE devices SET org_id = $2, workspace_id = $3, status = $4
		 WHERE id = $1
		 RETURNING `+deviceColumns,
		deviceID, orgID, ws, status))
}
```

- [ ] **Step 6: Run the whole store package**

Run: `cd cloud && go test ./internal/store/ -count=1 -v 2>&1 | grep -E "^--- |^ok|^FAIL"`

Expected: PASS — the twelve tests from the predecessor plan, six org-scoped device tests, and five inventory tests.

- [ ] **Step 7: Commit**

```bash
git add cloud/internal/store/device.go cloud/internal/store/device_inventory.go cloud/internal/store/device_test.go cloud/internal/store/device_inventory_test.go
git commit -m "feat(cloud): add the Postgres device store with inventory and tenant scoping"
```

---

### Task 3: Gateway and claim operations

**Files:**
- Create: `cloud/internal/store/device_gateway.go`
- Test: `cloud/internal/store/device_gateway_test.go`

**Interfaces:**
- Consumes: `store.Device`, `auth.HashToken`, `auth.NewToken`, status constants.
- Produces:
  - `(*Store).RegisterUnclaimed(ctx, deviceID, model string) (*Device, error)` — upsert by the id the hardware reports.
  - `(*Store).SetDeviceOnline(ctx, deviceID string, online bool) error`.
  - `(*Store).UpsertPendingDevice(ctx, deviceID, pairingCode, model string) error`.
  - `(*Store).DeviceByToken(ctx, deviceID, token string) (*Device, error)` — accepts `bootstrap:<deviceID>`.
  - `(*Store).ClaimDevice(ctx, orgID, workspaceID, pairingCode, name string) (*Device, string, error)` — returns the device and the one-time raw device token.

- [ ] **Step 1: Write the failing test**

Create `cloud/internal/store/device_gateway_test.go`:

```go
package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestRegisterUnclaimedCreatesThenReuses(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	first, err := s.RegisterUnclaimed(ctx, "nexiq_pi_1", "raspberry-pi")
	if err != nil {
		t.Fatalf("RegisterUnclaimed: %v", err)
	}
	if first.ID != "nexiq_pi_1" {
		t.Fatalf("id = %q, want the id the hardware reported", first.ID)
	}

	again, err := s.RegisterUnclaimed(ctx, "nexiq_pi_1", "raspberry-pi")
	if err != nil {
		t.Fatalf("second RegisterUnclaimed: %v", err)
	}
	if again.ID != first.ID {
		t.Fatal("a reconnecting device must not create a second row")
	}

	all, err := s.ListInventory(ctx, "")
	if err != nil {
		t.Fatalf("ListInventory: %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("inventory has %d devices, want 1", len(all))
	}
}

func TestSetDeviceOnlineTogglesAndStamps(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	if _, err := s.RegisterUnclaimed(ctx, "nexiq_pi_1", "raspberry-pi"); err != nil {
		t.Fatalf("RegisterUnclaimed: %v", err)
	}
	if err := s.SetDeviceOnline(ctx, "nexiq_pi_1", true); err != nil {
		t.Fatalf("SetDeviceOnline: %v", err)
	}

	d, err := s.DeviceByID(ctx, "", "nexiq_pi_1")
	if err != nil {
		t.Fatalf("DeviceByID: %v", err)
	}
	if !d.Online {
		t.Fatal("device should be online")
	}
	if d.LastSeen == nil {
		t.Fatal("last_seen should be stamped when a device reports in")
	}
}

func TestDeviceByTokenAcceptsBootstrapAndRejectsWrongToken(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	if _, err := s.RegisterUnclaimed(ctx, "nexiq_pi_1", "raspberry-pi"); err != nil {
		t.Fatalf("RegisterUnclaimed: %v", err)
	}

	if _, err := s.DeviceByToken(ctx, "nexiq_pi_1", "bootstrap:nexiq_pi_1"); err != nil {
		t.Fatalf("bootstrap token must be accepted before provisioning: %v", err)
	}
	if _, err := s.DeviceByToken(ctx, "nexiq_pi_1", "bootstrap:some_other_device"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a bootstrap token for another device must be refused, got %v", err)
	}
	if _, err := s.DeviceByToken(ctx, "nexiq_pi_1", "totally-wrong"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a wrong token must be refused, got %v", err)
	}
}

func TestClaimDeviceBindsItAndIssuesAToken(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	if _, err := s.RegisterUnclaimed(ctx, "nexiq_pi_1", "raspberry-pi"); err != nil {
		t.Fatalf("RegisterUnclaimed: %v", err)
	}
	if err := s.UpsertPendingDevice(ctx, "nexiq_pi_1", "482913", "raspberry-pi"); err != nil {
		t.Fatalf("UpsertPendingDevice: %v", err)
	}

	d, token, err := s.ClaimDevice(ctx, org.ID, "", "482913", "Lobby Left")
	if err != nil {
		t.Fatalf("ClaimDevice: %v", err)
	}
	if d.OrgID != org.ID || d.Status != store.DeviceActive {
		t.Fatalf("claimed device = %+v, want org %s and active", d, org.ID)
	}
	if d.Name != "Lobby Left" {
		t.Fatalf("name = %q, want Lobby Left", d.Name)
	}
	if token == "" {
		t.Fatal("claim must return a device token")
	}
	if d.PairingCode != "" {
		t.Fatal("the pairing code must be cleared once used")
	}

	// The issued token must now authenticate the device.
	if _, err := s.DeviceByToken(ctx, "nexiq_pi_1", token); err != nil {
		t.Fatalf("issued device token does not authenticate: %v", err)
	}
}

func TestClaimDeviceRejectsAnUnknownPairingCode(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	if _, _, err := s.ClaimDevice(ctx, org.ID, "", "000000", ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestClaimedDeviceCannotBeClaimedAgain(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	acme, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg acme: %v", err)
	}
	globex, err := s.CreateOrg(ctx, "Globex", "globex")
	if err != nil {
		t.Fatalf("CreateOrg globex: %v", err)
	}
	if _, err := s.RegisterUnclaimed(ctx, "nexiq_pi_1", "raspberry-pi"); err != nil {
		t.Fatalf("RegisterUnclaimed: %v", err)
	}
	if err := s.UpsertPendingDevice(ctx, "nexiq_pi_1", "482913", "raspberry-pi"); err != nil {
		t.Fatalf("UpsertPendingDevice: %v", err)
	}
	if _, _, err := s.ClaimDevice(ctx, acme.ID, "", "482913", ""); err != nil {
		t.Fatalf("first claim: %v", err)
	}

	// Globex replaying the same code must not steal Acme's device.
	if _, _, err := s.ClaimDevice(ctx, globex.ID, "", "482913", ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("replayed pairing code: error = %v, want ErrNotFound", err)
	}
	d, err := s.DeviceByID(ctx, "", "nexiq_pi_1")
	if err != nil {
		t.Fatalf("DeviceByID: %v", err)
	}
	if d.OrgID != acme.ID {
		t.Fatalf("device owner = %q, want it to stay with acme", d.OrgID)
	}
}
```

- [ ] **Step 2: Run it to verify it fails**

Run: `cd cloud && go test ./internal/store/ -run "Gateway|Claim|Unclaimed" -count=1`

Expected: FAIL — `s.RegisterUnclaimed undefined`.

- [ ] **Step 3: Implement the gateway operations**

Create `cloud/internal/store/device_gateway.go`:

```go
package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/auth"
)

// RegisterUnclaimed records a device that connected before it was provisioned.
// The id comes from the hardware, so a reconnect updates rather than duplicates.
func (s *Store) RegisterUnclaimed(ctx context.Context, deviceID, model string) (*Device, error) {
	return scanDevice(s.pool.QueryRow(ctx,
		`INSERT INTO devices (id, model, status, online, last_seen)
		 VALUES ($1, $2, $3, true, now())
		 ON CONFLICT (id) DO UPDATE SET online = true, last_seen = now()
		 RETURNING `+deviceColumns,
		deviceID, model, DeviceUnassigned))
}

// SetDeviceOnline records a connect or disconnect.
func (s *Store) SetDeviceOnline(ctx context.Context, deviceID string, online bool) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE devices SET online = $2, last_seen = now() WHERE id = $1`, deviceID, online)
	return err
}

// UpsertPendingDevice stores the pairing code a device is displaying so an
// operator can claim it.
func (s *Store) UpsertPendingDevice(ctx context.Context, deviceID, pairingCode, model string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO devices (id, model, status, pairing_code, online, last_seen)
		 VALUES ($1, $2, $3, $4, true, now())
		 ON CONFLICT (id) DO UPDATE SET
		   pairing_code = EXCLUDED.pairing_code,
		   status       = CASE WHEN devices.org_id IS NULL THEN $3 ELSE devices.status END,
		   online       = true,
		   last_seen    = now()`,
		deviceID, model, DevicePairing, pairingCode)
	return err
}

// DeviceByToken authenticates a device socket. An unprovisioned device may
// present the provisional "bootstrap:<device_id>" token.
func (s *Store) DeviceByToken(ctx context.Context, deviceID, token string) (*Device, error) {
	if token == "bootstrap:"+deviceID {
		return s.DeviceByID(ctx, "", deviceID)
	}
	if strings.HasPrefix(token, "bootstrap:") {
		// A bootstrap token naming a different device is never valid here.
		return nil, ErrNotFound
	}
	return scanDevice(s.pool.QueryRow(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE id = $1 AND device_token_hash = $2`,
		deviceID, auth.HashToken(token)))
}

// ClaimDevice binds the device displaying pairingCode to an organization and
// issues its long-lived device token. The raw token is returned once.
func (s *Store) ClaimDevice(ctx context.Context, orgID, workspaceID, pairingCode, name string) (*Device, string, error) {
	token, hash, err := auth.NewToken()
	if err != nil {
		return nil, "", err
	}
	var ws *string
	if workspaceID != "" {
		ws = &workspaceID
	}
	var newName *string
	if name != "" {
		newName = &name
	}

	// Matching on pairing_code IS NOT NULL makes the claim single-use: the
	// first claim clears the code, so a replay finds no row.
	d, err := scanDevice(s.pool.QueryRow(ctx,
		`UPDATE devices SET
		   org_id = $1, workspace_id = $2,
		   name = COALESCE($3::text, name),
		   device_token_hash = $4,
		   pairing_code = NULL,
		   status = $5
		 WHERE pairing_code = $6
		 RETURNING `+deviceColumns,
		orgID, ws, newName, hash, DeviceActive, pairingCode))
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, ErrNotFound) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return d, token, nil
}
```

- [ ] **Step 4: Run the whole store package**

Run: `cd cloud && go test ./internal/store/ -count=1 -v 2>&1 | grep -cE "^--- PASS"`

Expected: 29 passing tests (12 from the predecessor plan + 6 + 5 + 6 here).

- [ ] **Step 5: Commit**

```bash
git add cloud/internal/store/device_gateway.go cloud/internal/store/device_gateway_test.go
git commit -m "feat(cloud): persist device pairing, presence, and claim"
```

---

### Task 4: Master-admin-only middleware gate

`RequireRole` lets a master admin through any role gate, which is right for org
routes but wrong for inventory routes — those must admit *only* master admins.

**Files:**
- Modify: `cloud/internal/httpmw/auth.go`
- Test: `cloud/internal/httpmw/master_test.go`

**Interfaces:**
- Consumes: `httpmw.PrincipalFrom`, `store.User.IsMasterAdmin`.
- Produces: `httpmw.RequireMasterAdmin() func(http.Handler) http.Handler`.

- [ ] **Step 1: Write the failing test**

Create `cloud/internal/httpmw/master_test.go`:

```go
package httpmw_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nexiq/signage/cloud/internal/httpmw"
	"github.com/nexiq/signage/cloud/internal/store"
)

func guardedProbe(t *testing.T, s *store.Store, token, slug string) int {
	t.Helper()
	h := httpmw.New(s).Authenticate(
		httpmw.RequireMasterAdmin()(http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })))

	req := httptest.NewRequest(http.MethodGet, "/v1/inventory/devices", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if slug != "" {
		req.Header.Set(httpmw.OrgSlugHeader, slug)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestRequireMasterAdminAdmitsMasterAdmin(t *testing.T) {
	f := newFixture(t)

	if code := guardedProbe(t, f.store, f.masterToken, ""); code != http.StatusOK {
		t.Fatalf("master admin on an inventory route: status = %d, want 200", code)
	}
}

func TestRequireMasterAdminRefusesOrgOwner(t *testing.T) {
	f := newFixture(t)

	if code := guardedProbe(t, f.store, f.acmeToken, "acme"); code != http.StatusForbidden {
		t.Fatalf("org owner on an inventory route: status = %d, want 403", code)
	}
}
```

`newFixture` and the token fields come from `auth_test.go` in this package.

- [ ] **Step 2: Run it to verify it fails**

Run: `cd cloud && go test ./internal/httpmw/ -count=1`

Expected: FAIL — `undefined: httpmw.RequireMasterAdmin`.

- [ ] **Step 3: Add the gate**

Append to `cloud/internal/httpmw/auth.go`:

```go
// RequireMasterAdmin admits only master admins. Unlike RequireRole, there is
// no escalation path — org roles are refused outright.
func RequireMasterAdmin() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFrom(r.Context())
			if !ok {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if !p.User.IsMasterAdmin() {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
```

- [ ] **Step 4: Run the tests**

Run: `cd cloud && go test ./internal/httpmw/ -count=1 -v 2>&1 | grep -cE "^--- PASS"`

Expected: 13 (11 from the predecessor plan + 2 here).

- [ ] **Step 5: Commit**

```bash
git add cloud/internal/httpmw/
git commit -m "feat(cloud): add a master-admin-only middleware gate"
```

---

### Task 5: Device HTTP endpoints

**Files:**
- Create: `cloud/internal/api/devices.go`
- Create: `cloud/internal/api/inventory.go`
- Test: `cloud/internal/api/devices_test.go`

**Interfaces:**
- Consumes: `store.Store`, `httpmw.PrincipalFrom`, `writeJSON` (already in `api.go`).
- Produces:
  - `api.NewDevices(s *store.Store) *Devices`.
  - `(*Devices).List`, `(*Devices).Claim`, `(*Devices).ByID` — `ByID` dispatches GET / PATCH / DELETE on `/v1/devices/{id}`.
  - `api.NewInventory(s *store.Store) *Inventory`.
  - `(*Inventory).Collection` — GET lists, POST registers, on `/v1/inventory/devices`.
  - `(*Inventory).Assign` — POST `/v1/inventory/devices/{id}/assign`.

- [ ] **Step 1: Write the failing test**

Create `cloud/internal/api/devices_test.go`:

```go
package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/httpmw"
	"github.com/nexiq/signage/cloud/internal/store"
)

// call runs one authenticated request through the middleware into handler.
func call(t *testing.T, s *store.Store, handler http.HandlerFunc, method, path, token, slug, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, bytes.NewReader([]byte(body)))
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("Authorization", "Bearer "+token)
	if slug != "" {
		r.Header.Set(httpmw.OrgSlugHeader, slug)
	}
	rec := httptest.NewRecorder()
	httpmw.New(s).Authenticate(handler).ServeHTTP(rec, r)
	return rec
}

func TestDeviceListShowsOnlyOwnOrg(t *testing.T) {
	f := newAPIFixture(t)
	d := api.NewDevices(f.store)

	rec := call(t, f.store, d.List, http.MethodGet, "/v1/devices", f.acmeToken, "acme", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	var out struct {
		Devices []struct {
			Serial string `json:"serial"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Devices) != 1 || out.Devices[0].Serial != "SN-ACME" {
		t.Fatalf("devices = %+v, want only SN-ACME", out.Devices)
	}
}

func TestDeviceGetRefusesAnotherOrgsDevice(t *testing.T) {
	f := newAPIFixture(t)
	d := api.NewDevices(f.store)

	rec := call(t, f.store, d.ByID, http.MethodGet, "/v1/devices/"+f.globexDeviceID, f.acmeToken, "acme", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("acme fetching a globex device: status = %d, want 404", rec.Code)
	}
}

func TestDevicePatchRenamesOwnDevice(t *testing.T) {
	f := newAPIFixture(t)
	d := api.NewDevices(f.store)

	rec := call(t, f.store, d.ByID, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID,
		f.acmeToken, "acme", `{"name":"Lobby Left"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	got, err := f.store.DeviceByID(context.Background(), "", f.acmeDeviceID)
	if err != nil {
		t.Fatalf("DeviceByID: %v", err)
	}
	if got.Name != "Lobby Left" {
		t.Fatalf("name = %q, want Lobby Left", got.Name)
	}
}

func TestDeviceDeleteReturnsItToInventory(t *testing.T) {
	f := newAPIFixture(t)
	d := api.NewDevices(f.store)

	rec := call(t, f.store, d.ByID, http.MethodDelete, "/v1/devices/"+f.acmeDeviceID, f.acmeToken, "acme", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (%s)", rec.Code, rec.Body.String())
	}

	got, err := f.store.DeviceByID(context.Background(), "", f.acmeDeviceID)
	if err != nil {
		t.Fatalf("DeviceByID: %v", err)
	}
	if got.OrgID != "" || got.Status != store.DeviceUnassigned {
		t.Fatalf("after delete: org=%q status=%q, want unassigned inventory", got.OrgID, got.Status)
	}
}

func TestDeviceClaimBindsAPendingDevice(t *testing.T) {
	f := newAPIFixture(t)
	ctx := context.Background()
	d := api.NewDevices(f.store)

	if _, err := f.store.RegisterUnclaimed(ctx, "nexiq_pi_new", "raspberry-pi"); err != nil {
		t.Fatalf("RegisterUnclaimed: %v", err)
	}
	if err := f.store.UpsertPendingDevice(ctx, "nexiq_pi_new", "482913", "raspberry-pi"); err != nil {
		t.Fatalf("UpsertPendingDevice: %v", err)
	}

	rec := call(t, f.store, d.Claim, http.MethodPost, "/v1/devices/claim",
		f.acmeToken, "acme", `{"pairing_code":"482913","name":"Kitchen"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	var out struct {
		DeviceToken string `json:"device_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.DeviceToken == "" {
		t.Fatal("claim response carried no device token")
	}
}

func TestInventoryRegisterAndAssign(t *testing.T) {
	f := newAPIFixture(t)
	inv := api.NewInventory(f.store)

	rec := call(t, f.store, inv.Collection, http.MethodPost, "/v1/inventory/devices",
		f.masterToken, "", `{"serial":"SN-NEW","model":"raspberry-pi-5"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("register: status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	var created struct {
		Device struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"device"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.Device.Status != store.DeviceUnassigned {
		t.Fatalf("status = %q, want unassigned", created.Device.Status)
	}

	rec = call(t, f.store, inv.Assign, http.MethodPost,
		"/v1/inventory/devices/"+created.Device.ID+"/assign",
		f.masterToken, "", `{"org_id":"`+f.acmeID+`","ship":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("assign: status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	got, err := f.store.DeviceByID(context.Background(), "", created.Device.ID)
	if err != nil {
		t.Fatalf("DeviceByID: %v", err)
	}
	if got.OrgID != f.acmeID || got.Status != store.DeviceShipped {
		t.Fatalf("assigned device = %+v, want acme + shipped", got)
	}
}
```

Add this fixture to the same file:

```go
type apiFixture struct {
	store          *store.Store
	acmeID         string
	acmeToken      string
	masterToken    string
	acmeDeviceID   string
	globexDeviceID string
}

func newAPIFixture(t *testing.T) *apiFixture {
	t.Helper()
	ctx := context.Background()
	s := seed(t) // from identity_test.go: orgs acme + globex, owner@acme.test, boss@nexiq.app

	acme, err := s.OrgBySlug(ctx, "acme")
	if err != nil {
		t.Fatalf("OrgBySlug acme: %v", err)
	}
	globex, err := s.OrgBySlug(ctx, "globex")
	if err != nil {
		t.Fatalf("OrgBySlug globex: %v", err)
	}

	f := &apiFixture{store: s, acmeID: acme.ID}

	for _, spec := range []struct {
		serial string
		org    string
		dst    *string
	}{
		{"SN-ACME", acme.ID, &f.acmeDeviceID},
		{"SN-GLOBEX", globex.ID, &f.globexDeviceID},
	} {
		d, err := s.RegisterDevice(ctx, spec.serial, "raspberry-pi-4", "")
		if err != nil {
			t.Fatalf("RegisterDevice %s: %v", spec.serial, err)
		}
		if _, err := s.AssignDevice(ctx, d.ID, spec.org, "", false); err != nil {
			t.Fatalf("AssignDevice %s: %v", spec.serial, err)
		}
		*spec.dst = d.ID
	}

	_, acmeBody := login(t, s, "owner@acme.test", "s3cret", "acme")
	f.acmeToken, _ = acmeBody["token"].(string)
	_, masterBody := login(t, s, "boss@nexiq.app", "s3cret", "")
	f.masterToken, _ = masterBody["token"].(string)
	return f
}
```

- [ ] **Step 2: Run it to verify it fails**

Run: `cd cloud && go test ./internal/api/ -count=1`

Expected: FAIL — `undefined: api.NewDevices`.

- [ ] **Step 3: Implement the org-scoped device handlers**

Create `cloud/internal/api/devices.go`:

```go
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/nexiq/signage/cloud/internal/httpmw"
	"github.com/nexiq/signage/cloud/internal/store"
)

// Devices serves the org-scoped device endpoints.
type Devices struct {
	store *store.Store
}

// NewDevices returns a Devices backed by s.
func NewDevices(s *store.Store) *Devices {
	return &Devices{store: s}
}

// orgOf returns the organization the request is scoped to. A master admin on
// the master host has none, which is an error for org-scoped routes.
func orgOf(r *http.Request) (string, bool) {
	p, ok := httpmw.PrincipalFrom(r.Context())
	if !ok || p.Org == nil {
		return "", false
	}
	return p.Org.ID, true
}

// List returns the caller's own fleet. GET /v1/devices
func (d *Devices) List(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgOf(r)
	if !ok {
		http.Error(w, "organization required", http.StatusBadRequest)
		return
	}
	devices, err := d.store.ListDevices(r.Context(), orgID)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if devices == nil {
		devices = []*store.Device{}
	}
	writeJSON(w, map[string]any{"devices": devices})
}

// Claim binds a pending device by its pairing code. POST /v1/devices/claim
func (d *Devices) Claim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	orgID, ok := orgOf(r)
	if !ok {
		http.Error(w, "organization required", http.StatusBadRequest)
		return
	}
	var body struct {
		PairingCode string `json:"pairing_code"`
		Name        string `json:"name"`
		WorkspaceID string `json:"workspace_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	device, token, err := d.store.ClaimDevice(r.Context(), orgID, body.WorkspaceID, body.PairingCode, body.Name)
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "invalid or expired pairing code", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"device": device, "device_token": token})
}

// ByID dispatches GET, PATCH and DELETE on /v1/devices/{id}.
func (d *Devices) ByID(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgOf(r)
	if !ok {
		http.Error(w, "organization required", http.StatusBadRequest)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/devices/")
	if id == "" || strings.Contains(id, "/") {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	switch r.Method {
	case http.MethodGet:
		device, err := d.store.DeviceByID(r.Context(), orgID, id)
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"device": device})

	case http.MethodPatch:
		var body struct {
			Name        *string `json:"name"`
			WorkspaceID *string `json:"workspace_id"`
			PlaylistID  *string `json:"playlist_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		device, err := d.store.UpdateDevice(r.Context(), orgID, id, body.Name, body.WorkspaceID, body.PlaylistID)
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"device": device})

	case http.MethodDelete:
		err := d.store.UnassignDevice(r.Context(), orgID, id)
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
```

- [ ] **Step 4: Implement the inventory handlers**

Create `cloud/internal/api/inventory.go`:

```go
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/nexiq/signage/cloud/internal/httpmw"
	"github.com/nexiq/signage/cloud/internal/store"
)

// Inventory serves the master-admin device inventory. Every route must be
// mounted behind httpmw.RequireMasterAdmin.
type Inventory struct {
	store *store.Store
}

// NewInventory returns an Inventory backed by s.
func NewInventory(s *store.Store) *Inventory {
	return &Inventory{store: s}
}

// Collection lists the whole fleet (GET, optional ?status=) or registers a new
// unit (POST). /v1/inventory/devices
func (i *Inventory) Collection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		devices, err := i.store.ListInventory(r.Context(), r.URL.Query().Get("status"))
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if devices == nil {
			devices = []*store.Device{}
		}
		writeJSON(w, map[string]any{"devices": devices})

	case http.MethodPost:
		var body struct {
			Serial string `json:"serial"`
			Model  string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if body.Serial == "" {
			http.Error(w, "serial is required", http.StatusBadRequest)
			return
		}

		var registeredBy string
		if p, ok := httpmw.PrincipalFrom(r.Context()); ok {
			registeredBy = p.User.ID
		}
		device, err := i.store.RegisterDevice(r.Context(), body.Serial, body.Model, registeredBy)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"device": device})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// Assign hands a device to an organization.
// POST /v1/inventory/devices/{id}/assign
func (i *Inventory) Assign(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/v1/inventory/devices/")
	id := strings.TrimSuffix(rest, "/assign")
	if id == "" || id == rest {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	var body struct {
		OrgID       string `json:"org_id"`
		WorkspaceID string `json:"workspace_id"`
		Ship        bool   `json:"ship"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if body.OrgID == "" {
		http.Error(w, "org_id is required", http.StatusBadRequest)
		return
	}

	device, err := i.store.AssignDevice(r.Context(), id, body.OrgID, body.WorkspaceID, body.Ship)
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"device": device})
}
```

- [ ] **Step 5: Run the api package**

Run: `cd cloud && go test ./internal/api/ -count=1 -v 2>&1 | grep -cE "^--- PASS"`

Expected: 14 (8 identity tests from the predecessor plan + 6 here).

- [ ] **Step 6: Commit**

```bash
git add cloud/internal/api/devices.go cloud/internal/api/inventory.go cloud/internal/api/devices_test.go
git commit -m "feat(cloud): serve org device and master inventory endpoints"
```

---

### Task 6: Move the WebSocket gateway onto Postgres

**Files:**
- Modify: `cloud/internal/gateway/hub.go`
- Modify: `cloud/cmd/server/main.go`

**Interfaces:**
- Consumes: `store.Store`, `store.ErrNotFound`, `RegisterUnclaimed`, `SetDeviceOnline`, `UpsertPendingDevice`, `DeviceByToken`.
- Produces: `gateway.New(s *store.Store) *Hub` — same `ServeWS` and `Send` surface, now persistent.

- [ ] **Step 1: Repoint the hub**

In `cloud/internal/gateway/hub.go`, replace the import of `legacystore` with
`"context"` and `"github.com/nexiq/signage/cloud/internal/store"`, then change
the struct, constructor, and the four store calls:

```go
type Hub struct {
	store *store.Store
	mu    sync.Mutex
	conns map[string]*websocket.Conn
}

func New(st *store.Store) *Hub {
	return &Hub{store: st, conns: map[string]*websocket.Conn{}}
}
```

Inside `ServeWS`, the device-auth block becomes:

```go
	ctx := r.Context()
	if _, err := h.store.DeviceByToken(ctx, deviceID, token); err != nil {
		// Unknown device: record it provisionally so claim_ready can work.
		if _, err := h.store.RegisterUnclaimed(ctx, deviceID, "raspberry-pi"); err != nil {
			http.Error(w, "internal error", 500)
			return
		}
	}
```

The presence calls become, in order: after a successful upgrade,

```go
	_ = h.store.SetDeviceOnline(context.Background(), deviceID, true)
```

in the deferred cleanup,

```go
		_ = h.store.SetDeviceOnline(context.Background(), deviceID, false)
```

and in the message loop,

```go
		case "heartbeat":
			_ = h.store.SetDeviceOnline(context.Background(), deviceID, true)
		case "claim_ready":
			var p struct {
				PairingCode string `json:"pairing_code"`
				DeviceID    string `json:"device_id"`
			}
			if json.Unmarshal(msg.Payload, &p) == nil && p.PairingCode != "" {
				_ = h.store.UpsertPendingDevice(context.Background(), deviceID, p.PairingCode, "raspberry-pi")
			}
```

The read loop outlives the request, so it uses `context.Background()` rather
than `r.Context()`, which is cancelled when `ServeWS` returns.

- [ ] **Step 2: Mount the new routes**

In `cloud/cmd/server/main.go`, build the hub on Postgres and register the
device routes ahead of the legacy catch-all. Replace the hub construction and
the `mux` block with:

```go
	gw := gateway.New(pg)
	devices := api.NewDevices(pg)
	inventory := api.NewInventory(pg)
	masterOnly := httpmw.RequireMasterAdmin()

	// Legacy in-memory endpoints, ported to Postgres in the next plan.
	legacy := legacystore.NewMemory()
	legacy.EnsureDemo()

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/auth/login", identity.Login)
	mux.HandleFunc("/v1/auth/logout", identity.Logout)
	mux.Handle("/v1/me", mw.Authenticate(http.HandlerFunc(identity.Me)))

	mux.Handle("/v1/devices", mw.Authenticate(http.HandlerFunc(devices.List)))
	mux.Handle("/v1/devices/claim", mw.Authenticate(http.HandlerFunc(devices.Claim)))
	mux.Handle("/v1/devices/", mw.Authenticate(http.HandlerFunc(devices.ByID)))

	mux.Handle("/v1/inventory/devices", mw.Authenticate(masterOnly(http.HandlerFunc(inventory.Collection))))
	mux.Handle("/v1/inventory/devices/", mw.Authenticate(masterOnly(http.HandlerFunc(inventory.Assign))))

	mux.Handle("/v1/", api.New(legacy, legacyGateway).Handler())
	mux.HandleFunc("/v1/device/ws", gw.ServeWS)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	})
```

`api.New` still expects a legacy hub, so keep one for it until the next plan
removes both:

```go
	legacyGateway := gateway.NewLegacy(legacy)
```

Add that constructor to `cloud/internal/gateway/hub.go`, alongside the
Postgres one — it is deleted with the rest of the legacy path:

```go
// LegacyHub serves the not-yet-ported endpoints that still read the in-memory
// store. It is removed when those endpoints move to Postgres.
type LegacyHub struct {
	store *legacystore.Memory
	mu    sync.Mutex
	conns map[string]*websocket.Conn
}

// NewLegacy returns a hub backed by the in-memory store.
func NewLegacy(st *legacystore.Memory) *LegacyHub {
	return &LegacyHub{store: st, conns: map[string]*websocket.Conn{}}
}

// Send is the only method the legacy API calls.
func (h *LegacyHub) Send(deviceID, typ string, payload interface{}) error {
	h.mu.Lock()
	conn := h.conns[deviceID]
	h.mu.Unlock()
	if conn == nil {
		return errOffline
	}
	body, _ := json.Marshal(map[string]interface{}{"type": typ, "payload": payload})
	return conn.WriteMessage(websocket.TextMessage, body)
}
```

Then change `api.New`'s signature in `cloud/internal/api/api.go` from
`gw *gateway.Hub` to `gw *gateway.LegacyHub`, and the `Server.gw` field to
match. Keep the `legacystore` import there.

- [ ] **Step 3: Build and vet**

Run: `cd cloud && go build ./... && go vet ./...`

Expected: both exit 0.

- [ ] **Step 4: Run the full suite**

Run: `cd cloud && go test ./... -count=1 2>&1 | grep -E "^(ok|FAIL)"`

Expected: every package ok.

- [ ] **Step 5: Verify the device lifecycle end to end**

Start Postgres and the server (8790 avoids the dev machine's occupied 8787 and 8788):

```bash
cd cloud && docker compose up -d
export NEXIQ_DATABASE_URL=postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable
NEXIQ_API_ADDR=:8790 go run ./cmd/server
```

In a second shell, walk the whole flow:

```bash
B=localhost:8790
MASTER=$(curl -s -X POST $B/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"boss@nexiq.app","password":"s3cret"}' | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
ACME=$(curl -s -X POST $B/v1/auth/login -H 'Content-Type: application/json' -H 'X-Org-Slug: acme' \
  -d '{"email":"owner@acme.test","password":"s3cret"}' | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')

# master registers stock
curl -s -X POST $B/v1/inventory/devices -H "Authorization: Bearer $MASTER" \
  -H 'Content-Type: application/json' -d '{"serial":"SN-0001","model":"raspberry-pi-5"}'

# an org owner must not reach inventory
curl -s -o /dev/null -w 'org on inventory: HTTP %{http_code}\n' $B/v1/inventory/devices \
  -H "Authorization: Bearer $ACME" -H 'X-Org-Slug: acme'

# org lists its own fleet
curl -s $B/v1/devices -H "Authorization: Bearer $ACME" -H 'X-Org-Slug: acme'
```

Expected: the register call returns a device with `"status":"unassigned"`; the
org's inventory attempt returns **403**; the fleet list returns `{"devices":[]}`.

- [ ] **Step 6: Commit**

```bash
git add cloud/internal/gateway/hub.go cloud/internal/api/api.go cloud/cmd/server/main.go
git commit -m "feat(cloud): move the device gateway and routes onto Postgres"
```

---

## Done when

- `go test ./...` passes in `cloud/`, including the cross-tenant device tests.
- A master admin can register hardware, list the whole fleet, and assign a unit to an org; an org owner gets 403 on every inventory route.
- An org owner sees only their own devices, and gets 404 — not 403 — when naming another org's device id.
- A device that connects, reports a pairing code, and is claimed keeps its identity across a server restart.
- Unassigning a device returns it to inventory with its token cleared.

## Follow-on plans

1. **Remaining resource port** — playlists, media, groups, schedules, layouts, widgets, approvals, walls, mesh servers, play events, activity; then delete `legacystore` and `LegacyHub`.
2. **Node dev-server parity** — the same endpoint surface in `cloud/dev-server.mjs`, `protocol/cloud-openapi.yaml` updated, port moved off 8788.
3. **Admin design system** — Tailwind v4 + shadcn/ui, AppShell rebuild, existing pages restyled.
4. **Admin multi-tenant UI** — subdomain detection, `X-Org-Slug` on every request, master-admin console, org Team page.

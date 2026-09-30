# Postgres Auth & Tenancy Core — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the Go control plane a PostgreSQL-backed identity layer — organizations, users, sessions, workspaces — with argon2id passwords and subdomain-scoped tenancy that is enforced, not merely recorded.

**Architecture:** A new `internal/db` package owns the pgx pool and goose-embedded migrations. Thin per-entity store packages wrap SQL. `internal/auth` owns password hashing and session-token minting. `internal/httpmw` resolves the bearer token plus the `X-Org-Slug` header into a `Principal`, cross-checking that the authenticated user actually belongs to the org named by the subdomain. Login and `/v1/me` are re-wired onto this stack; the legacy in-memory store stays mounted for not-yet-ported endpoints and is deleted in a later plan.

**Tech Stack:** Go 1.27 (module `github.com/nexiq/signage/cloud`), PostgreSQL 16 via Docker, `github.com/jackc/pgx/v5`, `github.com/pressly/goose/v3`, `golang.org/x/crypto/argon2`.

**Spec:** `docs/superpowers/specs/2026-09-22-multi-tenant-admin-platform-design.md`

## Global Constraints

- Module path is `github.com/nexiq/signage/cloud`. All new packages live under `cloud/internal/`.
- Primary keys are **prefixed TEXT ids**, not UUIDs — matching the existing `org_demo` / `user_demo` / `pl_welcome` convention used by both backends and the admin UI. Format: `<prefix>_<12 lowercase hex chars>`.
- Roles are exactly three strings: `master_admin`, `org_owner`, `workspace_editor`. A `master_admin` has `org_id IS NULL`; every other role has `org_id IS NOT NULL`. Enforced by a DB CHECK constraint, not only in Go.
- Passwords are argon2id. The legacy `sha256("nexiq:"+p)` scheme is never used for new code.
- Session tokens are opaque random strings. Only their SHA-256 hash is stored; the raw token is returned once at login and never persisted server-side.
- Tenancy rule: an org-scoped request carries `X-Org-Slug`. The server resolves the org from that slug and **rejects** the request unless the authenticated user's `org_id` matches it. `master_admin` bypasses the match. A request with no `X-Org-Slug` is master-admin-only.
- Both the Go server and the Node dev-server move off port 8787 to **8788** (`NEXIQ_API_ADDR`), because 8787 is occupied on the developer machine. `VITE_API_URL` follows.
- Postgres dev/test container listens on host port **5433** to avoid colliding with any local 5432 install.
- Tests that need Postgres **fail loudly** when `NEXIQ_TEST_DATABASE_URL` is unset — they must never silently skip, because they are the tenant-isolation tests.

## File Structure

| Path | Responsibility |
|------|----------------|
| `cloud/docker-compose.yml` | Postgres 16 for dev and tests (host port 5433) |
| `cloud/internal/ids/ids.go` | Prefixed-id generation, shared by every store |
| `cloud/internal/db/db.go` | pgxpool open/close, config from `NEXIQ_DATABASE_URL` |
| `cloud/internal/db/migrate.go` | goose runner over an embedded migrations FS |
| `cloud/internal/db/migrations/00001_core_tenancy.sql` | organizations, users, sessions, workspaces |
| `cloud/internal/auth/password.go` | argon2id hash + verify |
| `cloud/internal/auth/token.go` | session token minting and hashing |
| `cloud/internal/store/types.go` | `Organization`, `User`, `Session`, `Workspace` structs |
| `cloud/internal/store/org.go` | organization queries |
| `cloud/internal/store/user.go` | user queries |
| `cloud/internal/store/session.go` | session queries |
| `cloud/internal/httpmw/auth.go` | bearer + org-slug resolution into a `Principal`, role gate |
| `cloud/internal/api/identity.go` | `/v1/auth/login`, `/v1/auth/logout`, `/v1/me` on Postgres |
| `cloud/internal/testdb/testdb.go` | per-test isolated migrated database |
| `cloud/internal/legacystore/memory.go` | *(moved)* the old in-memory store, deleted in a later plan |
| `cloud/cmd/nexiqctl/main.go` | bootstrap CLI: `create-master-admin`, `seed-demo` |
| `cloud/cmd/server/main.go` | *(modify)* wire pool, migrations, identity routes, port 8788 |

**Transitional note:** the old in-memory store keeps serving the device/playlist/asset endpoints, but it moves out of the way first (Task 5) because it declares `User`, `Device`, `Playlist`, `Asset`, and `PlaylistItem` — the exact names the Postgres store needs. This plan moves only the identity path onto Postgres. The remaining endpoints are ported in the following plans, after which `legacystore` is deleted.

---

### Task 1: Postgres environment, db package, and prefixed ids

**Files:**
- Create: `cloud/docker-compose.yml`
- Create: `cloud/internal/db/db.go`
- Create: `cloud/internal/ids/ids.go`
- Test: `cloud/internal/ids/ids_test.go`
- Modify: `cloud/go.mod`

**Interfaces:**
- Consumes: nothing (first task).
- Produces:
  - `db.Open(ctx context.Context) (*pgxpool.Pool, error)` — reads `NEXIQ_DATABASE_URL`.
  - `db.OpenURL(ctx context.Context, url string) (*pgxpool.Pool, error)`.
  - `db.ErrNoDatabaseURL` — sentinel error.
  - `ids.New(prefix string) string` — returns `<prefix>_<12 hex>`.

- [ ] **Step 1: Add the Postgres dev/test container**

Create `cloud/docker-compose.yml`:

```yaml
services:
  postgres:
    image: postgres:16-alpine
    container_name: nexiq-postgres
    environment:
      POSTGRES_USER: nexiq
      POSTGRES_PASSWORD: nexiq
      POSTGRES_DB: nexiq
    ports:
      - "5433:5432"
    volumes:
      - nexiq-pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U nexiq"]
      interval: 5s
      timeout: 5s
      retries: 10

volumes:
  nexiq-pgdata:
```

- [ ] **Step 2: Start it and confirm it is healthy**

Run: `cd cloud && docker compose up -d && docker compose ps`

Expected: the `nexiq-postgres` service shows as running/healthy. If host port 5433 is taken, stop whatever holds it rather than changing the port — every connection string in this plan assumes 5433.

- [ ] **Step 3: Write the failing id test**

Create `cloud/internal/ids/ids_test.go`:

```go
package ids

import (
	"regexp"
	"testing"
)

var orgIDPattern = regexp.MustCompile(`^org_[0-9a-f]{12}$`)

func TestNewHasPrefixAndHexSuffix(t *testing.T) {
	got := New("org")
	if !orgIDPattern.MatchString(got) {
		t.Fatalf("New(org) = %q, want match %s", got, orgIDPattern)
	}
}

func TestNewIsUnique(t *testing.T) {
	seen := make(map[string]bool, 1000)
	for i := 0; i < 1000; i++ {
		id := New("user")
		if seen[id] {
			t.Fatalf("New returned duplicate id %q after %d calls", id, i)
		}
		seen[id] = true
	}
}
```

- [ ] **Step 4: Run it to make sure it fails**

Run: `cd cloud && go test ./internal/ids/ -v`

Expected: FAIL — `undefined: New`.

- [ ] **Step 5: Implement id generation**

Create `cloud/internal/ids/ids.go`:

```go
// Package ids generates the prefixed identifiers used across the control plane.
package ids

import (
	"crypto/rand"
	"encoding/hex"
)

// New returns an id of the form "<prefix>_<12 lowercase hex chars>".
func New(prefix string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic("ids: entropy source failed: " + err.Error())
	}
	return prefix + "_" + hex.EncodeToString(b)
}
```

- [ ] **Step 6: Run it to make sure it passes**

Run: `cd cloud && go test ./internal/ids/ -v`

Expected: PASS — both tests.

- [ ] **Step 7: Add pgx and implement the db package**

Run: `cd cloud && go get github.com/jackc/pgx/v5@latest`

Create `cloud/internal/db/db.go`:

```go
// Package db owns the PostgreSQL connection pool and schema migrations.
package db

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNoDatabaseURL is returned when NEXIQ_DATABASE_URL is not set.
var ErrNoDatabaseURL = errors.New("db: NEXIQ_DATABASE_URL is not set")

// Open connects using the NEXIQ_DATABASE_URL environment variable.
func Open(ctx context.Context) (*pgxpool.Pool, error) {
	url := os.Getenv("NEXIQ_DATABASE_URL")
	if url == "" {
		return nil, ErrNoDatabaseURL
	}
	return OpenURL(ctx, url)
}

// OpenURL connects to an explicit connection string and verifies the connection.
func OpenURL(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 10
	cfg.MaxConnLifetime = time.Hour

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
```

- [ ] **Step 8: Verify it builds and vets clean**

Run: `cd cloud && go build ./... && go vet ./...`

Expected: both exit 0 with no output.

- [ ] **Step 9: Commit**

```bash
git add cloud/docker-compose.yml cloud/internal/db/ cloud/internal/ids/ cloud/go.mod cloud/go.sum
git commit -m "feat(cloud): add Postgres pool, prefixed ids, and dev container"
```

---

### Task 2: Core tenancy migrations and test harness

**Files:**
- Create: `cloud/internal/db/migrations/00001_core_tenancy.sql`
- Create: `cloud/internal/db/migrate.go`
- Create: `cloud/internal/testdb/testdb.go`
- Test: `cloud/internal/db/migrate_test.go`

**Interfaces:**
- Consumes: `db.OpenURL`, `ids.New` (Task 1).
- Produces:
  - `db.Migrate(url string) error` — applies all embedded migrations.
  - `testdb.New(t *testing.T) *pgxpool.Pool` — isolated, migrated database per test, dropped on cleanup.

- [ ] **Step 1: Write the migration**

Create `cloud/internal/db/migrations/00001_core_tenancy.sql`:

```sql
-- +goose Up
CREATE TABLE organizations (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    slug       TEXT NOT NULL UNIQUE,
    status     TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    org_id        TEXT REFERENCES organizations(id) ON DELETE CASCADE,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    name          TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL CHECK (role IN ('master_admin', 'org_owner', 'workspace_editor')),
    status        TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'invited', 'disabled')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT users_master_admin_has_no_org CHECK (
        (role = 'master_admin' AND org_id IS NULL)
        OR (role <> 'master_admin' AND org_id IS NOT NULL)
    )
);
CREATE INDEX users_org_id_idx ON users (org_id);

CREATE TABLE sessions (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

CREATE TABLE workspaces (
    id         TEXT PRIMARY KEY,
    org_id     TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX workspaces_org_id_idx ON workspaces (org_id);

-- +goose Down
DROP TABLE workspaces;
DROP TABLE sessions;
DROP TABLE users;
DROP TABLE organizations;
```

- [ ] **Step 2: Add goose and write the migration runner**

Run: `cd cloud && go get github.com/pressly/goose/v3@latest`

Create `cloud/internal/db/migrate.go`:

```go
package db

import (
	"database/sql"
	"embed"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Migrate applies every pending migration to the database at url.
func Migrate(url string) error {
	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	return goose.Up(sqlDB, "migrations")
}
```

- [ ] **Step 3: Write the test harness**

Create `cloud/internal/testdb/testdb.go`:

```go
// Package testdb provisions isolated, migrated PostgreSQL databases for tests.
package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/ids"
)

const envVar = "NEXIQ_TEST_DATABASE_URL"

// New creates a fresh database, applies all migrations, and returns a pool for
// it. The database is dropped when the test finishes.
//
// It FAILS the test when NEXIQ_TEST_DATABASE_URL is unset — these tests guard
// tenant isolation and must never silently skip.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()

	adminURL := os.Getenv(envVar)
	if adminURL == "" {
		t.Fatalf("%s is not set.\nStart the dev database and export it:\n"+
			"  cd cloud && docker compose up -d\n"+
			"  export %s=postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable",
			envVar, envVar)
	}

	ctx := context.Background()
	admin, err := db.OpenURL(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect to %s: %v", envVar, err)
	}

	name := ids.New("nexiq_test")
	if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s", name)); err != nil {
		admin.Close()
		t.Fatalf("create test database %s: %v", name, err)
	}
	admin.Close()

	testURL := withDBName(t, adminURL, name)
	if err := db.Migrate(testURL); err != nil {
		t.Fatalf("migrate test database %s: %v", name, err)
	}

	pool, err := db.OpenURL(ctx, testURL)
	if err != nil {
		t.Fatalf("connect to test database %s: %v", name, err)
	}

	t.Cleanup(func() {
		pool.Close()
		cleanup, err := db.OpenURL(context.Background(), adminURL)
		if err != nil {
			t.Logf("drop %s: reconnect failed: %v", name, err)
			return
		}
		defer cleanup.Close()
		_, err = cleanup.Exec(context.Background(),
			fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", name))
		if err != nil {
			t.Logf("drop %s: %v", name, err)
		}
	})

	return pool
}

func withDBName(t *testing.T, raw, name string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse %s: %v", envVar, err)
	}
	u.Path = "/" + name
	return u.String()
}
```

- [ ] **Step 4: Write the schema tests**

Create `cloud/internal/db/migrate_test.go`:

```go
package db_test

import (
	"context"
	"testing"

	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestMigrationsCreateCoreTables(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	for _, table := range []string{"organizations", "users", "sessions", "workspaces"} {
		var exists bool
		err := pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.tables
			                WHERE table_schema = 'public' AND table_name = $1)`,
			table).Scan(&exists)
		if err != nil {
			t.Fatalf("query for table %s: %v", table, err)
		}
		if !exists {
			t.Errorf("table %s was not created by migrations", table)
		}
	}
}

func TestMasterAdminMustNotHaveOrg(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx,
		`INSERT INTO organizations (id, name, slug) VALUES ('org_1', 'Acme', 'acme')`); err != nil {
		t.Fatalf("insert org: %v", err)
	}

	_, err := pool.Exec(ctx,
		`INSERT INTO users (id, org_id, email, password_hash, role)
		 VALUES ('user_1', 'org_1', 'boss@nexiq.app', 'x', 'master_admin')`)
	if err == nil {
		t.Fatal("expected CHECK violation: a master_admin must not belong to an org")
	}
}

func TestOrgRoleRequiresOrg(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	_, err := pool.Exec(ctx,
		`INSERT INTO users (id, org_id, email, password_hash, role)
		 VALUES ('user_1', NULL, 'owner@acme.test', 'x', 'org_owner')`)
	if err == nil {
		t.Fatal("expected CHECK violation: an org_owner must belong to an org")
	}
}

func TestOrgSlugIsUnique(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx,
		`INSERT INTO organizations (id, name, slug) VALUES ('org_1', 'Acme', 'acme')`); err != nil {
		t.Fatalf("insert first org: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO organizations (id, name, slug) VALUES ('org_2', 'Acme Two', 'acme')`); err == nil {
		t.Fatal("expected unique violation on organizations.slug")
	}
}

func TestDeletingOrgCascadesToUsersAndWorkspaces(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	mustExec(t, pool, `INSERT INTO organizations (id, name, slug) VALUES ('org_1', 'Acme', 'acme')`)
	mustExec(t, pool, `INSERT INTO users (id, org_id, email, password_hash, role)
	                   VALUES ('user_1', 'org_1', 'owner@acme.test', 'x', 'org_owner')`)
	mustExec(t, pool, `INSERT INTO workspaces (id, org_id, name) VALUES ('ws_1', 'org_1', 'Lobby')`)
	mustExec(t, pool, `DELETE FROM organizations WHERE id = 'org_1'`)

	var users, workspaces int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workspaces`).Scan(&workspaces); err != nil {
		t.Fatalf("count workspaces: %v", err)
	}
	if users != 0 || workspaces != 0 {
		t.Fatalf("after deleting org: users=%d workspaces=%d, want 0 and 0", users, workspaces)
	}
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql); err != nil {
		t.Fatalf("exec %s: %v", sql, err)
	}
}
```

The import block for this file is:

```go
import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexiq/signage/cloud/internal/testdb"
)
```

- [ ] **Step 5: Run the tests and confirm the schema is right**

Run:
```bash
cd cloud
export NEXIQ_TEST_DATABASE_URL=postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable
go test ./internal/db/ -v
```

Expected: PASS — all five tests. Three of them assert that the CHECK and UNIQUE constraints actually reject bad rows; if any of those pass trivially, the migration is wrong. Fix the SQL, never the test.

- [ ] **Step 6: Confirm the harness fails loudly without the env var**

Run: `cd cloud && env -u NEXIQ_TEST_DATABASE_URL go test ./internal/db/ -run TestMigrationsCreateCoreTables`

Expected: FAIL naming `NEXIQ_TEST_DATABASE_URL` and the docker compose command. It must **fail**, not skip.

- [ ] **Step 7: Commit**

```bash
git add cloud/internal/db/ cloud/internal/testdb/ cloud/go.mod cloud/go.sum
git commit -m "feat(cloud): add core tenancy schema with enforced role/org constraints"
```

---

### Task 3: argon2id password hashing

**Files:**
- Create: `cloud/internal/auth/password.go`
- Test: `cloud/internal/auth/password_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `auth.HashPassword(password string) (string, error)` — PHC-format argon2id string.
  - `auth.VerifyPassword(password, encoded string) (bool, error)`.
  - `auth.ErrInvalidHash` — returned for a malformed encoded hash.

- [ ] **Step 1: Write the failing test**

Create `cloud/internal/auth/password_test.go`:

```go
package auth

import (
	"strings"
	"testing"
)

func TestHashPasswordIsNotPlaintext(t *testing.T) {
	hash, err := HashPassword("correct-horse")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if strings.Contains(hash, "correct-horse") {
		t.Fatal("encoded hash leaks the plaintext password")
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("hash = %q, want an $argon2id$ PHC string", hash)
	}
}

func TestVerifyPasswordAcceptsCorrectPassword(t *testing.T) {
	hash, err := HashPassword("correct-horse")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	ok, err := VerifyPassword("correct-horse", hash)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !ok {
		t.Fatal("VerifyPassword rejected the correct password")
	}
}

func TestVerifyPasswordRejectsWrongPassword(t *testing.T) {
	hash, err := HashPassword("correct-horse")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	ok, err := VerifyPassword("battery-staple", hash)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if ok {
		t.Fatal("VerifyPassword accepted the wrong password")
	}
}

func TestHashPasswordUsesDistinctSalts(t *testing.T) {
	a, err := HashPassword("same")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	b, err := HashPassword("same")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if a == b {
		t.Fatal("two hashes of the same password are identical; the salt is not random")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, bad := range []string{"", "plaintext", "$argon2id$broken", "$bcrypt$v=19$x$y$z"} {
		if _, err := VerifyPassword("whatever", bad); err != ErrInvalidHash {
			t.Errorf("VerifyPassword(_, %q) error = %v, want ErrInvalidHash", bad, err)
		}
	}
}
```

- [ ] **Step 2: Run it to make sure it fails**

Run: `cd cloud && go test ./internal/auth/ -v`

Expected: FAIL — `undefined: HashPassword`.

- [ ] **Step 3: Implement argon2id hashing**

Run: `cd cloud && go get golang.org/x/crypto@latest`

Create `cloud/internal/auth/password.go`:

```go
// Package auth owns password hashing and session-token minting.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonTime    = 1
	argonMemory  = 64 * 1024
	argonThreads = 4
	argonKeyLen  = 32
	argonSaltLen = 16
)

// ErrInvalidHash is returned when an encoded hash cannot be parsed.
var ErrInvalidHash = errors.New("auth: malformed password hash")

// HashPassword returns a PHC-format argon2id hash with a fresh random salt.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// VerifyPassword reports whether password matches the encoded argon2id hash.
func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, ErrInvalidHash
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, ErrInvalidHash
	}

	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false, ErrInvalidHash
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, ErrInvalidHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, ErrInvalidHash
	}

	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
```

- [ ] **Step 4: Run the tests and make sure they pass**

Run: `cd cloud && go test ./internal/auth/ -v`

Expected: PASS — all five tests.

- [ ] **Step 5: Commit**

```bash
git add cloud/internal/auth/ cloud/go.mod cloud/go.sum
git commit -m "feat(cloud): hash passwords with argon2id"
```

---

### Task 4: Session token minting

**Files:**
- Create: `cloud/internal/auth/token.go`
- Test: `cloud/internal/auth/token_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `auth.NewToken() (token string, hash string, err error)` — 32 random bytes, base64url-encoded, plus its SHA-256 hex hash.
  - `auth.HashToken(token string) string` — SHA-256 hex, used to look a session up.
  - `auth.SessionTTL` — `30 * 24 * time.Hour`.

- [ ] **Step 1: Write the failing test**

Create `cloud/internal/auth/token_test.go`:

```go
package auth

import (
	"strings"
	"testing"
)

func TestNewTokenReturnsMatchingHash(t *testing.T) {
	token, hash, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if token == "" || hash == "" {
		t.Fatalf("NewToken returned empty values: token=%q hash=%q", token, hash)
	}
	if got := HashToken(token); got != hash {
		t.Fatalf("HashToken(token) = %q, want %q", got, hash)
	}
}

func TestNewTokenHashIsNotTheToken(t *testing.T) {
	token, hash, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if strings.Contains(hash, token) {
		t.Fatal("stored hash contains the raw token")
	}
	if len(hash) != 64 {
		t.Fatalf("hash length = %d, want 64 hex chars of SHA-256", len(hash))
	}
}

func TestNewTokenIsUnique(t *testing.T) {
	seen := make(map[string]bool, 500)
	for i := 0; i < 500; i++ {
		token, _, err := NewToken()
		if err != nil {
			t.Fatalf("NewToken: %v", err)
		}
		if seen[token] {
			t.Fatalf("NewToken returned a duplicate after %d calls", i)
		}
		seen[token] = true
	}
}
```

- [ ] **Step 2: Run it to make sure it fails**

Run: `cd cloud && go test ./internal/auth/ -run TestNewToken -v`

Expected: FAIL — `undefined: NewToken`.

- [ ] **Step 3: Implement token minting**

Create `cloud/internal/auth/token.go`:

```go
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"
)

// SessionTTL is how long a freshly issued session stays valid.
const SessionTTL = 30 * 24 * time.Hour

// NewToken mints a session token and the hash to store for it. The raw token is
// returned to the client once and never persisted.
func NewToken() (token string, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken returns the hex SHA-256 of a session token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
```

- [ ] **Step 4: Run the tests and make sure they pass**

Run: `cd cloud && go test ./internal/auth/ -v`

Expected: PASS — all eight tests in the package.

- [ ] **Step 5: Commit**

```bash
git add cloud/internal/auth/
git commit -m "feat(cloud): mint opaque session tokens, store only their hash"
```

---

### Task 5: Move the legacy in-memory store aside

`cloud/internal/store/memory.go` already declares `User`, `Device`, `Playlist`, `Asset`, and `PlaylistItem` in package `store`. The Postgres store needs those same names, so the legacy code moves to its own package first. Nothing about its behavior changes — this is a rename, and the endpoints it serves keep working until a later plan deletes it.

**Files:**
- Create: `cloud/internal/legacystore/memory.go` (moved from `cloud/internal/store/memory.go`)
- Delete: `cloud/internal/store/memory.go`
- Modify: `cloud/internal/api/api.go` (5 type qualifiers)
- Modify: `cloud/internal/gateway/hub.go` (2 type qualifiers)
- Modify: `cloud/cmd/server/main.go` (1 constructor call)

**Interfaces:**
- Consumes: nothing.
- Produces: `legacystore.Memory`, `legacystore.NewMemory()`, `legacystore.User`, `legacystore.Device`, `legacystore.Playlist`, `legacystore.PlaylistItem`, `legacystore.Asset` — identical to their previous `store.*` spellings.

- [ ] **Step 1: Move the file and rename its package**

```bash
cd cloud
mkdir -p internal/legacystore
mv internal/store/memory.go internal/legacystore/memory.go
sed -i 's/^package store$/package legacystore/' internal/legacystore/memory.go
```

Use plain `mv`, not `git mv` — at the time of writing `cloud/` is still untracked, and `git mv` refuses to move a file that is not under version control.

- [ ] **Step 2: Confirm the build breaks exactly where expected**

Run: `cd cloud && go build ./... 2>&1 | head -20`

Expected: FAIL — undefined `store.Memory`, `store.User`, `store.PlaylistItem`, `store.NewMemory` in `internal/api/api.go`, `internal/gateway/hub.go`, and `cmd/server/main.go`. These are the only three files that should appear.

- [ ] **Step 3: Repoint the three consumers**

```bash
cd cloud
sed -i 's#"github.com/nexiq/signage/cloud/internal/store"#"github.com/nexiq/signage/cloud/internal/legacystore"#' \
  internal/api/api.go internal/gateway/hub.go cmd/server/main.go
sed -i 's/\bstore\.Memory\b/legacystore.Memory/g; s/\bstore\.User\b/legacystore.User/g; s/\bstore\.PlaylistItem\b/legacystore.PlaylistItem/g; s/\bstore\.NewMemory\b/legacystore.NewMemory/g' \
  internal/api/api.go internal/gateway/hub.go cmd/server/main.go
```

Note: the `s.store.Xxx(...)` *method* calls are field accesses on the `Server`/`Hub` struct, not package qualifiers — the patterns above deliberately do not touch them.

- [ ] **Step 4: Verify the build and vet are clean again**

Run: `cd cloud && go build ./... && go vet ./...`

Expected: both exit 0. If `go vet` still reports `store.` references, the struct field named `store` was rewritten by mistake — revert with `git checkout` and redo Step 3 with the exact patterns given.

- [ ] **Step 5: Confirm the server still starts**

Run: `cd cloud && go run ./cmd/server`

Expected: `NEXIQ cloud listening on :8787` (the port moves in Task 9). Stop it with Ctrl+C.

- [ ] **Step 6: Commit**

```bash
git add cloud/internal/legacystore/ cloud/internal/store/ cloud/internal/api/api.go cloud/internal/gateway/hub.go cloud/cmd/server/main.go
git commit -m "refactor(cloud): move the in-memory store to legacystore"
```

---

### Task 6: Organization and workspace stores

**Files:**
- Create: `cloud/internal/store/types.go`
- Create: `cloud/internal/store/org.go`
- Test: `cloud/internal/store/org_test.go`

**Interfaces:**
- Consumes: `ids.New`, `testdb.New`.
- Produces:
  - Types `store.Organization{ID, Name, Slug, Status, CreatedAt}`, `store.Workspace{ID, OrgID, Name, CreatedAt}`.
  - `store.New(pool *pgxpool.Pool) *Store`.
  - `(*Store).CreateOrg(ctx, name, slug string) (*Organization, error)`.
  - `(*Store).OrgBySlug(ctx, slug string) (*Organization, error)`.
  - `(*Store).ListOrgs(ctx) ([]*Organization, error)`.
  - `(*Store).CreateWorkspace(ctx, orgID, name string) (*Workspace, error)`.
  - `(*Store).ListWorkspaces(ctx, orgID string) ([]*Workspace, error)`.
  - `store.ErrNotFound`, `store.ErrSlugTaken`.

- [ ] **Step 1: Write the failing test**

Create `cloud/internal/store/org_test.go`:

```go
package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestCreateAndFetchOrgBySlug(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	created, err := s.CreateOrg(ctx, "Acme Coffee", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	if created.Slug != "acme" || created.Name != "Acme Coffee" {
		t.Fatalf("CreateOrg returned %+v", created)
	}
	if created.Status != "active" {
		t.Fatalf("new org status = %q, want active", created.Status)
	}

	found, err := s.OrgBySlug(ctx, "acme")
	if err != nil {
		t.Fatalf("OrgBySlug: %v", err)
	}
	if found.ID != created.ID {
		t.Fatalf("OrgBySlug returned id %q, want %q", found.ID, created.ID)
	}
}

func TestOrgBySlugUnknownReturnsErrNotFound(t *testing.T) {
	s := store.New(testdb.New(t))

	_, err := s.OrgBySlug(context.Background(), "nope")
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("OrgBySlug(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestCreateOrgRejectsDuplicateSlug(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	if _, err := s.CreateOrg(ctx, "Acme", "acme"); err != nil {
		t.Fatalf("first CreateOrg: %v", err)
	}
	_, err := s.CreateOrg(ctx, "Acme Two", "acme")
	if !errors.Is(err, store.ErrSlugTaken) {
		t.Fatalf("duplicate CreateOrg error = %v, want ErrSlugTaken", err)
	}
}

func TestListWorkspacesIsScopedToOneOrg(t *testing.T) {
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

	if _, err := s.CreateWorkspace(ctx, acme.ID, "Lobby"); err != nil {
		t.Fatalf("CreateWorkspace acme: %v", err)
	}
	if _, err := s.CreateWorkspace(ctx, globex.ID, "Warehouse"); err != nil {
		t.Fatalf("CreateWorkspace globex: %v", err)
	}

	got, err := s.ListWorkspaces(ctx, acme.ID)
	if err != nil {
		t.Fatalf("ListWorkspaces: %v", err)
	}
	if len(got) != 1 || got[0].Name != "Lobby" {
		t.Fatalf("ListWorkspaces(acme) = %+v, want exactly the Lobby workspace", got)
	}
}
```

- [ ] **Step 2: Run it to make sure it fails**

Run: `cd cloud && go test ./internal/store/ -v`

Expected: FAIL — `undefined: store.New`. The `store` package is empty after Task 5, so these are the first files in it.

- [ ] **Step 3: Write the shared types**

Create `cloud/internal/store/types.go`:

```go
package store

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Sentinel errors returned by the Postgres-backed stores.
var (
	ErrNotFound   = errors.New("store: not found")
	ErrSlugTaken  = errors.New("store: organization slug already in use")
	ErrEmailTaken = errors.New("store: email already in use")
)

// Store is the PostgreSQL-backed control-plane store.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a Store backed by pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Organization is a tenant. Its slug is the subdomain it is reached at.
type Organization struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// Workspace is a subdivision of an organization.
type Workspace struct {
	ID        string    `json:"id"`
	OrgID     string    `json:"org_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// User is an operator account. OrgID is empty for a master admin.
type User struct {
	ID           string    `json:"id"`
	OrgID        string    `json:"org_id,omitempty"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

// IsMasterAdmin reports whether u may act across every organization.
func (u *User) IsMasterAdmin() bool { return u.Role == RoleMasterAdmin }

// Role constants. These are the only values the users.role CHECK accepts.
const (
	RoleMasterAdmin     = "master_admin"
	RoleOrgOwner        = "org_owner"
	RoleWorkspaceEditor = "workspace_editor"
)
```

- [ ] **Step 4: Implement the organization and workspace queries**

Create `cloud/internal/store/org.go`:

```go
package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nexiq/signage/cloud/internal/ids"
)

const uniqueViolation = "23505"

// CreateOrg inserts an organization and returns it.
func (s *Store) CreateOrg(ctx context.Context, name, slug string) (*Organization, error) {
	org := &Organization{ID: ids.New("org"), Name: name, Slug: slug}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO organizations (id, name, slug)
		 VALUES ($1, $2, $3)
		 RETURNING status, created_at`,
		org.ID, org.Name, org.Slug,
	).Scan(&org.Status, &org.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return nil, ErrSlugTaken
		}
		return nil, err
	}
	return org, nil
}

// OrgBySlug looks an organization up by the slug it is reached at.
func (s *Store) OrgBySlug(ctx context.Context, slug string) (*Organization, error) {
	org := &Organization{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, slug, status, created_at FROM organizations WHERE slug = $1`,
		slug,
	).Scan(&org.ID, &org.Name, &org.Slug, &org.Status, &org.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return org, nil
}

// ListOrgs returns every organization, newest first.
func (s *Store) ListOrgs(ctx context.Context) ([]*Organization, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, slug, status, created_at FROM organizations ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Organization
	for rows.Next() {
		org := &Organization{}
		if err := rows.Scan(&org.ID, &org.Name, &org.Slug, &org.Status, &org.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, org)
	}
	return out, rows.Err()
}

// CreateWorkspace inserts a workspace under an organization.
func (s *Store) CreateWorkspace(ctx context.Context, orgID, name string) (*Workspace, error) {
	ws := &Workspace{ID: ids.New("ws"), OrgID: orgID, Name: name}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO workspaces (id, org_id, name) VALUES ($1, $2, $3) RETURNING created_at`,
		ws.ID, ws.OrgID, ws.Name,
	).Scan(&ws.CreatedAt)
	if err != nil {
		return nil, err
	}
	return ws, nil
}

// ListWorkspaces returns the workspaces of exactly one organization.
func (s *Store) ListWorkspaces(ctx context.Context, orgID string) ([]*Workspace, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, org_id, name, created_at FROM workspaces WHERE org_id = $1 ORDER BY name`,
		orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Workspace
	for rows.Next() {
		ws := &Workspace{}
		if err := rows.Scan(&ws.ID, &ws.OrgID, &ws.Name, &ws.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}
```

- [ ] **Step 5: Run the tests and make sure they pass**

Run: `cd cloud && go test ./internal/store/ -v`

Expected: PASS — all four tests.

- [ ] **Step 6: Commit**

```bash
git add cloud/internal/store/types.go cloud/internal/store/org.go cloud/internal/store/org_test.go
git commit -m "feat(cloud): add Postgres organization and workspace stores"
```

---

### Task 7: User and session stores

**Files:**
- Create: `cloud/internal/store/user.go`
- Create: `cloud/internal/store/session.go`
- Test: `cloud/internal/store/user_test.go`
- Test: `cloud/internal/store/session_test.go`

**Interfaces:**
- Consumes: `store.Store`, `store.User`, `auth.HashToken`, `auth.SessionTTL`.
- Produces:
  - `(*Store).CreateUser(ctx, orgID, email, passwordHash, name, role string) (*User, error)` — pass `""` for orgID to create a master admin.
  - `(*Store).UserByEmail(ctx, email string) (*User, error)`.
  - `(*Store).CreateSession(ctx, userID, tokenHash string, expiresAt time.Time) (string, error)` — returns the session id.
  - `(*Store).UserBySessionToken(ctx, token string) (*User, error)` — rejects expired sessions, touches `last_seen_at`.
  - `(*Store).DeleteSession(ctx, token string) error`.

- [ ] **Step 1: Write the failing user test**

Create `cloud/internal/store/user_test.go`:

```go
package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestCreateOrgUserAndFetchByEmail(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}

	created, err := s.CreateUser(ctx, org.ID, "owner@acme.test", "hash", "Ada", store.RoleOrgOwner)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if created.OrgID != org.ID {
		t.Fatalf("user org_id = %q, want %q", created.OrgID, org.ID)
	}
	if created.IsMasterAdmin() {
		t.Fatal("an org_owner must not report as a master admin")
	}

	found, err := s.UserByEmail(ctx, "owner@acme.test")
	if err != nil {
		t.Fatalf("UserByEmail: %v", err)
	}
	if found.ID != created.ID || found.PasswordHash != "hash" {
		t.Fatalf("UserByEmail returned %+v", found)
	}
}

func TestCreateMasterAdminHasNoOrg(t *testing.T) {
	s := store.New(testdb.New(t))

	created, err := s.CreateUser(context.Background(), "", "boss@nexiq.app", "hash", "Boss", store.RoleMasterAdmin)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if created.OrgID != "" {
		t.Fatalf("master admin org_id = %q, want empty", created.OrgID)
	}
	if !created.IsMasterAdmin() {
		t.Fatal("master_admin user must report as a master admin")
	}
}

func TestCreateUserRejectsDuplicateEmail(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	if _, err := s.CreateUser(ctx, org.ID, "dup@acme.test", "h", "One", store.RoleOrgOwner); err != nil {
		t.Fatalf("first CreateUser: %v", err)
	}
	_, err = s.CreateUser(ctx, org.ID, "dup@acme.test", "h", "Two", store.RoleWorkspaceEditor)
	if !errors.Is(err, store.ErrEmailTaken) {
		t.Fatalf("duplicate CreateUser error = %v, want ErrEmailTaken", err)
	}
}

func TestUserByEmailUnknownReturnsErrNotFound(t *testing.T) {
	s := store.New(testdb.New(t))

	_, err := s.UserByEmail(context.Background(), "ghost@nowhere.test")
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UserByEmail(unknown) error = %v, want ErrNotFound", err)
	}
}
```

- [ ] **Step 2: Run it to make sure it fails**

Run: `cd cloud && go test ./internal/store/ -run TestCreate -v`

Expected: FAIL — `s.CreateUser undefined`.

- [ ] **Step 3: Implement the user store**

Create `cloud/internal/store/user.go`:

```go
package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nexiq/signage/cloud/internal/ids"
)

// CreateUser inserts an operator account. Pass an empty orgID to create a
// master admin; the database rejects any other combination of role and org.
func (s *Store) CreateUser(ctx context.Context, orgID, email, passwordHash, name, role string) (*User, error) {
	u := &User{
		ID:           ids.New("user"),
		OrgID:        orgID,
		Email:        email,
		PasswordHash: passwordHash,
		Name:         name,
		Role:         role,
	}

	var org any
	if orgID != "" {
		org = orgID
	}

	err := s.pool.QueryRow(ctx,
		`INSERT INTO users (id, org_id, email, password_hash, name, role)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING status, created_at`,
		u.ID, org, u.Email, u.PasswordHash, u.Name, u.Role,
	).Scan(&u.Status, &u.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return nil, ErrEmailTaken
		}
		return nil, err
	}
	return u, nil
}

// UserByEmail looks an account up by its unique email address.
func (s *Store) UserByEmail(ctx context.Context, email string) (*User, error) {
	return s.scanUser(s.pool.QueryRow(ctx,
		`SELECT id, org_id, email, password_hash, name, role, status, created_at
		 FROM users WHERE email = $1`, email))
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Store) scanUser(row rowScanner) (*User, error) {
	u := &User{}
	var orgID *string
	err := row.Scan(&u.ID, &orgID, &u.Email, &u.PasswordHash, &u.Name, &u.Role, &u.Status, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if orgID != nil {
		u.OrgID = *orgID
	}
	return u, nil
}
```

- [ ] **Step 4: Run the user tests and make sure they pass**

Run: `cd cloud && go test ./internal/store/ -v`

Expected: PASS — the four org tests plus the four user tests.

- [ ] **Step 5: Write the failing session test**

Create `cloud/internal/store/session_test.go`:

```go
package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func newUser(t *testing.T, s *store.Store) *store.User {
	t.Helper()
	ctx := context.Background()
	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	u, err := s.CreateUser(ctx, org.ID, "owner@acme.test", "hash", "Ada", store.RoleOrgOwner)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	return u
}

func TestUserBySessionTokenReturnsTheUser(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()
	u := newUser(t, s)

	token, hash, err := auth.NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if _, err := s.CreateSession(ctx, u.ID, hash, time.Now().Add(auth.SessionTTL)); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	got, err := s.UserBySessionToken(ctx, token)
	if err != nil {
		t.Fatalf("UserBySessionToken: %v", err)
	}
	if got.ID != u.ID {
		t.Fatalf("UserBySessionToken returned %q, want %q", got.ID, u.ID)
	}
}

func TestUserBySessionTokenRejectsExpiredSession(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()
	u := newUser(t, s)

	token, hash, err := auth.NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if _, err := s.CreateSession(ctx, u.ID, hash, time.Now().Add(-time.Minute)); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if _, err := s.UserBySessionToken(ctx, token); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expired session error = %v, want ErrNotFound", err)
	}
}

func TestUserBySessionTokenRejectsUnknownToken(t *testing.T) {
	s := store.New(testdb.New(t))

	if _, err := s.UserBySessionToken(context.Background(), "not-a-real-token"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown token error = %v, want ErrNotFound", err)
	}
}

func TestDeleteSessionRevokesTheToken(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()
	u := newUser(t, s)

	token, hash, err := auth.NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if _, err := s.CreateSession(ctx, u.ID, hash, time.Now().Add(auth.SessionTTL)); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := s.DeleteSession(ctx, token); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}

	if _, err := s.UserBySessionToken(ctx, token); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("revoked session error = %v, want ErrNotFound", err)
	}
}
```

- [ ] **Step 6: Run it to make sure it fails**

Run: `cd cloud && go test ./internal/store/ -run Session -v`

Expected: FAIL — `s.CreateSession undefined`.

- [ ] **Step 7: Implement the session store**

Create `cloud/internal/store/session.go`:

```go
package store

import (
	"context"
	"time"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/ids"
)

// CreateSession records a session for userID and returns the session id.
// tokenHash must be auth.HashToken of the token handed to the client.
func (s *Store) CreateSession(ctx context.Context, userID, tokenHash string, expiresAt time.Time) (string, error) {
	id := ids.New("sess")
	_, err := s.pool.Exec(ctx,
		`INSERT INTO sessions (id, user_id, token_hash, expires_at) VALUES ($1, $2, $3, $4)`,
		id, userID, tokenHash, expiresAt)
	if err != nil {
		return "", err
	}
	return id, nil
}

// UserBySessionToken resolves a raw bearer token to its user, refusing expired
// sessions. It touches last_seen_at on success.
func (s *Store) UserBySessionToken(ctx context.Context, token string) (*User, error) {
	hash := auth.HashToken(token)

	u, err := s.scanUser(s.pool.QueryRow(ctx,
		`SELECT u.id, u.org_id, u.email, u.password_hash, u.name, u.role, u.status, u.created_at
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = $1 AND s.expires_at > now()`, hash))
	if err != nil {
		return nil, err
	}

	if _, err := s.pool.Exec(ctx,
		`UPDATE sessions SET last_seen_at = now() WHERE token_hash = $1`, hash); err != nil {
		return nil, err
	}
	return u, nil
}

// DeleteSession revokes a session by its raw token.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM sessions WHERE token_hash = $1`, auth.HashToken(token))
	return err
}
```

- [ ] **Step 8: Run the whole store package and make sure it passes**

Run: `cd cloud && go test ./internal/store/ -v`

Expected: PASS — twelve tests. `TestUserBySessionTokenRejectsExpiredSession` is the one that proves expiry is enforced in SQL rather than assumed.

- [ ] **Step 9: Commit**

```bash
git add cloud/internal/store/user.go cloud/internal/store/session.go cloud/internal/store/user_test.go cloud/internal/store/session_test.go
git commit -m "feat(cloud): add Postgres user and session stores with enforced expiry"
```

---

### Task 8: Auth and tenancy middleware

This is the security core of the plan. Every test here describes an attack that must fail.

**Files:**
- Create: `cloud/internal/httpmw/auth.go`
- Test: `cloud/internal/httpmw/auth_test.go`

**Interfaces:**
- Consumes: `store.Store`, `store.User`, `store.Organization`, `store.ErrNotFound`.
- Produces:
  - `httpmw.Principal{User *store.User, Org *store.Organization}` — `Org` is nil in master-admin mode.
  - `httpmw.New(s *store.Store) *Middleware`.
  - `(*Middleware).Authenticate(next http.Handler) http.Handler`.
  - `httpmw.PrincipalFrom(ctx context.Context) (*Principal, bool)`.
  - `httpmw.RequireRole(roles ...string) func(http.Handler) http.Handler`.
  - `httpmw.OrgSlugHeader = "X-Org-Slug"`.

- [ ] **Step 1: Write the failing security tests**

Create `cloud/internal/httpmw/auth_test.go`:

```go
package httpmw_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/httpmw"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

type fixture struct {
	store       *store.Store
	acme        *store.Organization
	globex      *store.Organization
	acmeToken   string
	globexToken string
	masterToken string
}

func newFixture(t *testing.T) *fixture {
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

	f := &fixture{store: s, acme: acme, globex: globex}
	f.acmeToken = issue(t, s, acme.ID, "owner@acme.test", store.RoleOrgOwner)
	f.globexToken = issue(t, s, globex.ID, "owner@globex.test", store.RoleOrgOwner)
	f.masterToken = issue(t, s, "", "boss@nexiq.app", store.RoleMasterAdmin)
	return f
}

func issue(t *testing.T, s *store.Store, orgID, email, role string) string {
	t.Helper()
	ctx := context.Background()
	u, err := s.CreateUser(ctx, orgID, email, "hash", "Test", role)
	if err != nil {
		t.Fatalf("CreateUser %s: %v", email, err)
	}
	token, hash, err := auth.NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if _, err := s.CreateSession(ctx, u.ID, hash, time.Now().Add(auth.SessionTTL)); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	return token
}

// probe runs one request through Authenticate and reports the status code and
// the principal the handler saw.
func probe(t *testing.T, s *store.Store, token, orgSlug string) (int, *httpmw.Principal) {
	t.Helper()
	var seen *httpmw.Principal
	handler := httpmw.New(s).Authenticate(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			p, ok := httpmw.PrincipalFrom(r.Context())
			if !ok {
				t.Error("handler ran without a principal in context")
			}
			seen = p
			w.WriteHeader(http.StatusOK)
		}))

	req := httptest.NewRequest(http.MethodGet, "/v1/devices", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if orgSlug != "" {
		req.Header.Set(httpmw.OrgSlugHeader, orgSlug)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec.Code, seen
}

func TestOrgUserReachesOwnOrg(t *testing.T) {
	f := newFixture(t)

	code, p := probe(t, f.store, f.acmeToken, "acme")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if p.Org == nil || p.Org.ID != f.acme.ID {
		t.Fatalf("principal org = %+v, want acme", p.Org)
	}
}

// The central tenant-isolation guarantee: a valid token for one org must not
// reach another org by changing the subdomain.
func TestOrgUserCannotReachAnotherOrg(t *testing.T) {
	f := newFixture(t)

	code, _ := probe(t, f.store, f.acmeToken, "globex")
	if code != http.StatusForbidden {
		t.Fatalf("acme token against globex slug: status = %d, want 403", code)
	}
}

func TestOrgUserCannotUseMasterAdminHost(t *testing.T) {
	f := newFixture(t)

	code, _ := probe(t, f.store, f.acmeToken, "")
	if code != http.StatusForbidden {
		t.Fatalf("org token with no org slug: status = %d, want 403", code)
	}
}

func TestMasterAdminReachesAnyOrg(t *testing.T) {
	f := newFixture(t)

	for _, slug := range []string{"acme", "globex"} {
		code, p := probe(t, f.store, f.masterToken, slug)
		if code != http.StatusOK {
			t.Fatalf("master token against %s: status = %d, want 200", slug, code)
		}
		if p.Org == nil || p.Org.Slug != slug {
			t.Fatalf("master principal org = %+v, want %s", p.Org, slug)
		}
	}
}

func TestMasterAdminReachesMasterHostWithNoOrg(t *testing.T) {
	f := newFixture(t)

	code, p := probe(t, f.store, f.masterToken, "")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if p.Org != nil {
		t.Fatalf("principal org = %+v, want nil on the master host", p.Org)
	}
}

func TestMissingTokenIsUnauthorized(t *testing.T) {
	f := newFixture(t)

	if code, _ := probe(t, f.store, "", "acme"); code != http.StatusUnauthorized {
		t.Fatalf("no token: status = %d, want 401", code)
	}
}

func TestUnknownTokenIsUnauthorized(t *testing.T) {
	f := newFixture(t)

	if code, _ := probe(t, f.store, "made-up-token", "acme"); code != http.StatusUnauthorized {
		t.Fatalf("bogus token: status = %d, want 401", code)
	}
}

func TestExpiredTokenIsUnauthorized(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	u, err := f.store.CreateUser(ctx, f.acme.ID, "stale@acme.test", "hash", "Stale", store.RoleOrgOwner)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	token, hash, err := auth.NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if _, err := f.store.CreateSession(ctx, u.ID, hash, time.Now().Add(-time.Hour)); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if code, _ := probe(t, f.store, token, "acme"); code != http.StatusUnauthorized {
		t.Fatalf("expired token: status = %d, want 401", code)
	}
}

func TestUnknownOrgSlugIsNotFound(t *testing.T) {
	f := newFixture(t)

	if code, _ := probe(t, f.store, f.acmeToken, "does-not-exist"); code != http.StatusNotFound {
		t.Fatalf("unknown slug: status = %d, want 404", code)
	}
}

func TestSuspendedOrgIsForbidden(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	if _, err := f.store.SetOrgStatus(ctx, f.acme.ID, "suspended"); err != nil {
		t.Fatalf("SetOrgStatus: %v", err)
	}
	if code, _ := probe(t, f.store, f.acmeToken, "acme"); code != http.StatusForbidden {
		t.Fatalf("suspended org: status = %d, want 403", code)
	}
}

func TestRequireRoleRejectsInsufficientRole(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	u, err := f.store.CreateUser(ctx, f.acme.ID, "editor@acme.test", "hash", "Ed", store.RoleWorkspaceEditor)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	token, hash, err := auth.NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if _, err := f.store.CreateSession(ctx, u.ID, hash, time.Now().Add(auth.SessionTTL)); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	guarded := httpmw.New(f.store).Authenticate(
		httpmw.RequireRole(store.RoleOrgOwner)(http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })))

	req := httptest.NewRequest(http.MethodGet, "/v1/team", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(httpmw.OrgSlugHeader, "acme")
	rec := httptest.NewRecorder()
	guarded.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("workspace_editor against an org_owner route: status = %d, want 403", rec.Code)
	}
}
```

- [ ] **Step 2: Run it to make sure it fails**

Run: `cd cloud && go test ./internal/httpmw/ -v`

Expected: FAIL — the package does not exist, and `store.SetOrgStatus` is undefined.

- [ ] **Step 3: Add the missing store method**

Append to `cloud/internal/store/org.go`:

```go
// SetOrgStatus flips an organization between "active" and "suspended".
func (s *Store) SetOrgStatus(ctx context.Context, orgID, status string) (*Organization, error) {
	org := &Organization{}
	err := s.pool.QueryRow(ctx,
		`UPDATE organizations SET status = $2 WHERE id = $1
		 RETURNING id, name, slug, status, created_at`,
		orgID, status,
	).Scan(&org.ID, &org.Name, &org.Slug, &org.Status, &org.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return org, nil
}
```

- [ ] **Step 4: Implement the middleware**

Create `cloud/internal/httpmw/auth.go`:

```go
// Package httpmw resolves a request's bearer token and org subdomain into an
// authenticated, tenant-checked principal.
package httpmw

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/nexiq/signage/cloud/internal/store"
)

// OrgSlugHeader carries the org subdomain the browser was served from. It is
// absent on the master-admin host.
const OrgSlugHeader = "X-Org-Slug"

type contextKey struct{}

var principalKey contextKey

// Principal is the authenticated caller plus the organization the request is
// scoped to. Org is nil only for a master admin on the master-admin host.
type Principal struct {
	User *store.User
	Org  *store.Organization
}

// Middleware authenticates requests against the store.
type Middleware struct {
	store *store.Store
}

// New returns a Middleware backed by s.
func New(s *store.Store) *Middleware {
	return &Middleware{store: s}
}

// PrincipalFrom returns the principal attached by Authenticate.
func PrincipalFrom(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalKey).(*Principal)
	return p, ok
}

// Authenticate resolves the bearer token and the X-Org-Slug header, and
// refuses any request whose user does not belong to the named organization.
func (m *Middleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		user, err := m.store.UserBySessionToken(r.Context(), token)
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if user.Status != "active" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		slug := r.Header.Get(OrgSlugHeader)

		// No slug: the master-admin host. Only master admins may be here.
		if slug == "" {
			if !user.IsMasterAdmin() {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			serveWith(next, w, r, &Principal{User: user})
			return
		}

		org, err := m.store.OrgBySlug(r.Context(), slug)
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "organization not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if org.Status != "active" {
			http.Error(w, "organization suspended", http.StatusForbidden)
			return
		}

		// The tenant check: a non-master user must belong to this org.
		if !user.IsMasterAdmin() && user.OrgID != org.ID {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		serveWith(next, w, r, &Principal{User: user, Org: org})
	})
}

// RequireRole rejects a principal whose role is not in roles. A master admin
// always passes.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFrom(r.Context())
			if !ok {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if p.User.IsMasterAdmin() {
				next.ServeHTTP(w, r)
				return
			}
			for _, role := range roles {
				if p.User.Role == role {
					next.ServeHTTP(w, r)
					return
				}
			}
			http.Error(w, "forbidden", http.StatusForbidden)
		})
	}
}

func serveWith(next http.Handler, w http.ResponseWriter, r *http.Request, p *Principal) {
	next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(h, "Bearer ")
}
```

- [ ] **Step 5: Run the security tests and make sure every one passes**

Run: `cd cloud && go test ./internal/httpmw/ -v`

Expected: PASS — eleven tests. `TestOrgUserCannotReachAnotherOrg` is the single most important assertion in this plan; if it ever regresses, one customer can read another's fleet.

- [ ] **Step 6: Run the whole suite**

Run: `cd cloud && go test ./... `

Expected: PASS — every package.

- [ ] **Step 7: Commit**

```bash
git add cloud/internal/httpmw/ cloud/internal/store/org.go
git commit -m "feat(cloud): enforce tenant isolation in auth middleware"
```

---

### Task 9: Login, logout, and /v1/me on Postgres

**Files:**
- Create: `cloud/internal/api/identity.go`
- Test: `cloud/internal/api/identity_test.go`
- Modify: `cloud/cmd/server/main.go`
- Modify: `README.md`

**Interfaces:**
- Consumes: `store.Store`, `httpmw.Middleware`, `httpmw.PrincipalFrom`, `auth.VerifyPassword`, `auth.NewToken`, `auth.SessionTTL`.
- Produces:
  - `api.NewIdentity(s *store.Store) *Identity`.
  - `(*Identity).Login(w http.ResponseWriter, r *http.Request)` — `POST /v1/auth/login`.
  - `(*Identity).Logout(w http.ResponseWriter, r *http.Request)` — `POST /v1/auth/logout`.
  - `(*Identity).Me(w http.ResponseWriter, r *http.Request)` — `GET /v1/me`, behind `Authenticate`.

- [ ] **Step 1: Write the failing handler tests**

Create `cloud/internal/api/identity_test.go`:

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
	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/httpmw"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func seed(t *testing.T) *store.Store {
	t.Helper()
	ctx := context.Background()
	s := store.New(testdb.New(t))

	hash, err := auth.HashPassword("s3cret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	acme, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg acme: %v", err)
	}
	if _, err := s.CreateOrg(ctx, "Globex", "globex"); err != nil {
		t.Fatalf("CreateOrg globex: %v", err)
	}
	if _, err := s.CreateUser(ctx, acme.ID, "owner@acme.test", hash, "Ada", store.RoleOrgOwner); err != nil {
		t.Fatalf("CreateUser owner: %v", err)
	}
	if _, err := s.CreateUser(ctx, "", "boss@nexiq.app", hash, "Boss", store.RoleMasterAdmin); err != nil {
		t.Fatalf("CreateUser master: %v", err)
	}
	return s
}

func login(t *testing.T, s *store.Store, email, password, slug string) (int, map[string]any) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"email": email, "password": password})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if slug != "" {
		req.Header.Set(httpmw.OrgSlugHeader, slug)
	}
	rec := httptest.NewRecorder()
	api.NewIdentity(s).Login(rec, req)

	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestLoginSucceedsOnOwnOrgSubdomain(t *testing.T) {
	s := seed(t)

	code, body := login(t, s, "owner@acme.test", "s3cret", "acme")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", code, body)
	}
	if body["token"] == "" || body["token"] == nil {
		t.Fatal("login response carried no token")
	}
	if body["role"] != store.RoleOrgOwner {
		t.Fatalf("role = %v, want org_owner", body["role"])
	}
}

func TestLoginRejectsWrongPassword(t *testing.T) {
	s := seed(t)

	if code, _ := login(t, s, "owner@acme.test", "wrong", "acme"); code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", code)
	}
}

// An org user must not be able to sign in through another tenant's subdomain.
func TestLoginRejectsUserFromAnotherOrg(t *testing.T) {
	s := seed(t)

	if code, _ := login(t, s, "owner@acme.test", "s3cret", "globex"); code != http.StatusUnauthorized {
		t.Fatalf("acme user on globex subdomain: status = %d, want 401", code)
	}
}

func TestLoginRejectsOrgUserOnMasterHost(t *testing.T) {
	s := seed(t)

	if code, _ := login(t, s, "owner@acme.test", "s3cret", ""); code != http.StatusUnauthorized {
		t.Fatalf("org user on master host: status = %d, want 401", code)
	}
}

func TestLoginRejectsMasterAdminOnOrgSubdomain(t *testing.T) {
	s := seed(t)

	if code, _ := login(t, s, "boss@nexiq.app", "s3cret", "acme"); code != http.StatusUnauthorized {
		t.Fatalf("master admin on org subdomain: status = %d, want 401", code)
	}
}

func TestLoginSucceedsForMasterAdminOnMasterHost(t *testing.T) {
	s := seed(t)

	code, body := login(t, s, "boss@nexiq.app", "s3cret", "")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", code, body)
	}
	if body["role"] != store.RoleMasterAdmin {
		t.Fatalf("role = %v, want master_admin", body["role"])
	}
}

func TestMeReturnsUserOrgAndWorkspaces(t *testing.T) {
	s := seed(t)
	ctx := context.Background()

	org, err := s.OrgBySlug(ctx, "acme")
	if err != nil {
		t.Fatalf("OrgBySlug: %v", err)
	}
	if _, err := s.CreateWorkspace(ctx, org.ID, "Lobby"); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	_, loginBody := login(t, s, "owner@acme.test", "s3cret", "acme")
	token, _ := loginBody["token"].(string)

	req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(httpmw.OrgSlugHeader, "acme")
	rec := httptest.NewRecorder()

	identity := api.NewIdentity(s)
	httpmw.New(s).Authenticate(http.HandlerFunc(identity.Me)).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}

	var out struct {
		Email      string `json:"email"`
		Role       string `json:"role"`
		Org        *struct{ Slug string } `json:"org"`
		Workspaces []struct{ Name string } `json:"workspaces"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Email != "owner@acme.test" || out.Org == nil || out.Org.Slug != "acme" {
		t.Fatalf("/v1/me returned %+v", out)
	}
	if len(out.Workspaces) != 1 || out.Workspaces[0].Name != "Lobby" {
		t.Fatalf("workspaces = %+v, want exactly Lobby", out.Workspaces)
	}
}

func TestLogoutRevokesTheToken(t *testing.T) {
	s := seed(t)

	_, body := login(t, s, "owner@acme.test", "s3cret", "acme")
	token, _ := body["token"].(string)

	req := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	api.NewIdentity(s).Logout(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204", rec.Code)
	}
	if _, err := s.UserBySessionToken(context.Background(), token); err == nil {
		t.Fatal("token still resolves after logout")
	}
}
```

- [ ] **Step 2: Run it to make sure it fails**

Run: `cd cloud && go test ./internal/api/ -v`

Expected: FAIL — `undefined: api.NewIdentity`.

- [ ] **Step 3: Implement the identity handlers**

Create `cloud/internal/api/identity.go`:

```go
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/httpmw"
	"github.com/nexiq/signage/cloud/internal/store"
)

// Identity serves the Postgres-backed authentication endpoints.
type Identity struct {
	store *store.Store
}

// NewIdentity returns an Identity backed by s.
func NewIdentity(s *store.Store) *Identity {
	return &Identity{store: s}
}

// Login authenticates a user against the organization named by X-Org-Slug.
// An absent slug means the master-admin host, which only master admins may use.
func (i *Identity) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	slug := r.Header.Get(httpmw.OrgSlugHeader)

	var org *store.Organization
	if slug != "" {
		found, err := i.store.OrgBySlug(r.Context(), slug)
		if err != nil {
			// Do not distinguish an unknown org from bad credentials.
			unauthorized(w)
			return
		}
		if found.Status != "active" {
			unauthorized(w)
			return
		}
		org = found
	}

	user, err := i.store.UserByEmail(r.Context(), strings.TrimSpace(body.Email))
	if err != nil {
		unauthorized(w)
		return
	}
	if user.Status != "active" {
		unauthorized(w)
		return
	}

	// Host and account must agree before the password is even checked.
	switch {
	case org == nil && !user.IsMasterAdmin():
		unauthorized(w)
		return
	case org != nil && user.IsMasterAdmin():
		// Master admins sign in on the master host, not a tenant subdomain.
		unauthorized(w)
		return
	case org != nil && user.OrgID != org.ID:
		unauthorized(w)
		return
	}

	ok, err := auth.VerifyPassword(body.Password, user.PasswordHash)
	if err != nil || !ok {
		unauthorized(w)
		return
	}

	token, hash, err := auth.NewToken()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if _, err := i.store.CreateSession(r.Context(), user.ID, hash, time.Now().Add(auth.SessionTTL)); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	out := map[string]any{
		"token": token,
		"email": user.Email,
		"name":  user.Name,
		"role":  user.Role,
	}
	if org != nil {
		out["org_id"] = org.ID
		out["org_slug"] = org.Slug
	}
	writeJSON(w, out)
}

// Logout revokes the caller's session token.
func (i *Identity) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := i.store.DeleteSession(r.Context(), strings.TrimPrefix(h, "Bearer ")); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Me returns the authenticated user, their organization, and its workspaces.
// It must be mounted behind Middleware.Authenticate.
func (i *Identity) Me(w http.ResponseWriter, r *http.Request) {
	p, ok := httpmw.PrincipalFrom(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	out := map[string]any{
		"id":    p.User.ID,
		"email": p.User.Email,
		"name":  p.User.Name,
		"role":  p.User.Role,
	}

	if p.Org != nil {
		workspaces, err := i.store.ListWorkspaces(r.Context(), p.Org.ID)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if workspaces == nil {
			workspaces = []*store.Workspace{}
		}
		out["org"] = p.Org
		out["workspaces"] = workspaces
	} else {
		out["workspaces"] = []*store.Workspace{}
	}

	writeJSON(w, out)
}

func unauthorized(w http.ResponseWriter) {
	http.Error(w, "invalid credentials", http.StatusUnauthorized)
}
```

`writeJSON` already exists at `cloud/internal/api/api.go:231` and is in this same package — reuse it, do not add another helper.

- [ ] **Step 4: Run the handler tests and make sure they pass**

Run: `cd cloud && go test ./internal/api/ -v`

Expected: PASS — eight tests.

Two things here are deliberate and must not be "fixed" later:

- `TestLoginRejectsUserFromAnotherOrg` and `TestLoginRejectsMasterAdminOnOrgSubdomain` both expect a plain 401 rather than a more specific code. Login must not reveal whether an account exists on a given subdomain.
- A master admin *signs in* only on the master host, yet their token *may act on* any org subdomain (see `TestMasterAdminReachesAnyOrg` in Task 8). That asymmetry is the design: the console authenticates them at `admin.<domain>`, and when they operate on one tenant the frontend sends that tenant's `X-Org-Slug`.

- [ ] **Step 5: Wire the server**

Replace the body of `main()` in `cloud/cmd/server/main.go` with:

```go
func main() {
	addr := envOr("NEXIQ_API_ADDR", ":8788")

	ctx := context.Background()
	dbURL := os.Getenv("NEXIQ_DATABASE_URL")
	if dbURL == "" {
		log.Fatal("NEXIQ_DATABASE_URL is required, e.g. postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable")
	}
	if err := db.Migrate(dbURL); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	pool, err := db.OpenURL(ctx, dbURL)
	if err != nil {
		log.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	pg := store.New(pool)
	mw := httpmw.New(pg)
	identity := api.NewIdentity(pg)

	// Legacy in-memory endpoints, ported to Postgres in later plans.
	legacy := legacystore.NewMemory()
	legacy.EnsureDemo()
	gw := gateway.New(legacy)

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/auth/login", identity.Login)
	mux.HandleFunc("/v1/auth/logout", identity.Logout)
	mux.Handle("/v1/me", mw.Authenticate(http.HandlerFunc(identity.Me)))
	mux.Handle("/v1/", api.New(legacy, gw).Handler())
	mux.HandleFunc("/v1/device/ws", gw.ServeWS)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	})

	log.Printf("NEXIQ cloud listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, withCORS(mux)))
}
```

Imports for this file become:

```go
import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/gateway"
	"github.com/nexiq/signage/cloud/internal/httpmw"
	"github.com/nexiq/signage/cloud/internal/legacystore"
	"github.com/nexiq/signage/cloud/internal/store"
)
```

Also extend the CORS headers in `withCORS` so the browser may send the tenant header — change the `Access-Control-Allow-Headers` line to:

```go
w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Org-Slug")
```

- [ ] **Step 6: Verify the server runs end to end**

Run, in one shell:
```bash
cd cloud
export NEXIQ_DATABASE_URL=postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable
go run ./cmd/server
```

Expected: `NEXIQ cloud listening on :8788`, no migration errors.

In a second shell:
```bash
curl -s localhost:8788/healthz
```
Expected: `ok`.

- [ ] **Step 7: Update the README**

In `README.md`, replace the "Run cloud locally (development)" section's port and add the database prerequisite. The Go command becomes:

```bash
cd cloud && docker compose up -d
export NEXIQ_DATABASE_URL=postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable
go run ./cmd/server
# http://localhost:8788
```

and the admin command becomes:

```bash
cd apps/admin && npm install && npm run dev
# http://localhost:5173  (VITE_API_URL=http://localhost:8788)
# org admin:    http://acme.localhost:5173
# master admin: http://admin.localhost:5173
```

- [ ] **Step 8: Run the whole suite and commit**

Run: `cd cloud && go build ./... && go vet ./... && go test ./...`

Expected: PASS, no vet findings.

```bash
git add cloud/internal/api/identity.go cloud/internal/api/identity_test.go cloud/cmd/server/main.go README.md
git commit -m "feat(cloud): serve login, logout, and /v1/me from Postgres"
```

---

### Task 10: Bootstrap CLI

Without this there is no way to create the first master admin — the console cannot create one, because signing in to the console requires one.

**Files:**
- Create: `cloud/cmd/nexiqctl/main.go`
- Test: `cloud/cmd/nexiqctl/main_test.go`
- Modify: `README.md`

**Interfaces:**
- Consumes: `db.OpenURL`, `db.Migrate`, `store.New`, `auth.HashPassword`.
- Produces:
  - `createMasterAdmin(ctx context.Context, s *store.Store, email, password, name string) (*store.User, error)`.
  - `seedDemo(ctx context.Context, s *store.Store) error` — org `acme` + an owner, for local development.

- [ ] **Step 1: Write the failing test**

Create `cloud/cmd/nexiqctl/main_test.go`:

```go
package main

import (
	"context"
	"errors"
	"testing"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestCreateMasterAdminStoresAVerifiablePassword(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	created, err := createMasterAdmin(ctx, s, "boss@nexiq.app", "s3cret", "Boss")
	if err != nil {
		t.Fatalf("createMasterAdmin: %v", err)
	}
	if !created.IsMasterAdmin() {
		t.Fatalf("role = %q, want master_admin", created.Role)
	}
	if created.OrgID != "" {
		t.Fatalf("org_id = %q, want empty", created.OrgID)
	}

	found, err := s.UserByEmail(ctx, "boss@nexiq.app")
	if err != nil {
		t.Fatalf("UserByEmail: %v", err)
	}
	ok, err := auth.VerifyPassword("s3cret", found.PasswordHash)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !ok {
		t.Fatal("stored hash does not verify against the password that was set")
	}
}

func TestCreateMasterAdminRejectsDuplicateEmail(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	if _, err := createMasterAdmin(ctx, s, "boss@nexiq.app", "s3cret", "Boss"); err != nil {
		t.Fatalf("first createMasterAdmin: %v", err)
	}
	_, err := createMasterAdmin(ctx, s, "boss@nexiq.app", "other", "Boss Two")
	if !errors.Is(err, store.ErrEmailTaken) {
		t.Fatalf("duplicate error = %v, want ErrEmailTaken", err)
	}
}

func TestSeedDemoCreatesAnOrgWithAnOwner(t *testing.T) {
	s := store.New(testdb.New(t))
	ctx := context.Background()

	if err := seedDemo(ctx, s); err != nil {
		t.Fatalf("seedDemo: %v", err)
	}

	org, err := s.OrgBySlug(ctx, "acme")
	if err != nil {
		t.Fatalf("OrgBySlug(acme): %v", err)
	}
	owner, err := s.UserByEmail(ctx, "owner@acme.test")
	if err != nil {
		t.Fatalf("UserByEmail: %v", err)
	}
	if owner.OrgID != org.ID || owner.Role != store.RoleOrgOwner {
		t.Fatalf("seeded owner = %+v, want an org_owner of %s", owner, org.ID)
	}
}
```

- [ ] **Step 2: Run it to make sure it fails**

Run: `cd cloud && go test ./cmd/nexiqctl/ -v`

Expected: FAIL — `undefined: createMasterAdmin`.

- [ ] **Step 3: Implement the CLI**

Create `cloud/cmd/nexiqctl/main.go`:

```go
// Command nexiqctl performs control-plane bootstrap tasks that cannot be done
// from the admin console, such as creating the first master admin.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}

	ctx := context.Background()
	dbURL := os.Getenv("NEXIQ_DATABASE_URL")
	if dbURL == "" {
		log.Fatal("NEXIQ_DATABASE_URL is required")
	}
	pool, err := db.OpenURL(ctx, dbURL)
	if err != nil {
		log.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	s := store.New(pool)

	switch os.Args[1] {
	case "create-master-admin":
		fs := flag.NewFlagSet("create-master-admin", flag.ExitOnError)
		email := fs.String("email", "", "email address")
		password := fs.String("password", "", "password")
		name := fs.String("name", "", "display name")
		_ = fs.Parse(os.Args[2:])
		if *email == "" || *password == "" {
			log.Fatal("-email and -password are required")
		}
		user, err := createMasterAdmin(ctx, s, *email, *password, *name)
		if err != nil {
			log.Fatalf("create-master-admin: %v", err)
		}
		fmt.Printf("created master admin %s (%s)\n", user.Email, user.ID)

	case "seed-demo":
		if err := seedDemo(ctx, s); err != nil {
			log.Fatalf("seed-demo: %v", err)
		}
		fmt.Println("seeded org acme with owner@acme.test / s3cret")

	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: nexiqctl create-master-admin -email <e> -password <p> [-name <n>]")
	fmt.Fprintln(os.Stderr, "       nexiqctl seed-demo")
	os.Exit(2)
}

func createMasterAdmin(ctx context.Context, s *store.Store, email, password, name string) (*store.User, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	return s.CreateUser(ctx, "", email, hash, name, store.RoleMasterAdmin)
}

func seedDemo(ctx context.Context, s *store.Store) error {
	org, err := s.CreateOrg(ctx, "Acme Coffee", "acme")
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword("s3cret")
	if err != nil {
		return err
	}
	if _, err := s.CreateUser(ctx, org.ID, "owner@acme.test", hash, "Ada Owner", store.RoleOrgOwner); err != nil {
		return err
	}
	if _, err := s.CreateWorkspace(ctx, org.ID, "Lobby"); err != nil {
		return err
	}
	return nil
}
```

- [ ] **Step 4: Run the tests and make sure they pass**

Run: `cd cloud && go test ./cmd/nexiqctl/ -v`

Expected: PASS — three tests.

- [ ] **Step 5: Bootstrap a real master admin and log in as them**

Run:
```bash
cd cloud
export NEXIQ_DATABASE_URL=postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable
go run ./cmd/nexiqctl create-master-admin -email boss@nexiq.app -password s3cret -name Boss
go run ./cmd/nexiqctl seed-demo
```

Expected: both print a success line.

With the server running (`go run ./cmd/server`), verify the whole tenancy story by hand:

```bash
# master admin on the master host — expect a token
curl -s -X POST localhost:8788/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"boss@nexiq.app","password":"s3cret"}'

# org owner on their own subdomain — expect a token
curl -s -X POST localhost:8788/v1/auth/login \
  -H 'Content-Type: application/json' -H 'X-Org-Slug: acme' \
  -d '{"email":"owner@acme.test","password":"s3cret"}'

# org owner on the master host — expect 401
curl -s -o /dev/null -w '%{http_code}\n' -X POST localhost:8788/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"owner@acme.test","password":"s3cret"}'
```

Expected: a token, a token, then `401`.

- [ ] **Step 6: Document the bootstrap in the README**

Add to the "Run cloud locally (development)" section:

```bash
# First run only: create the master admin and demo tenant
go run ./cmd/nexiqctl create-master-admin -email boss@nexiq.app -password s3cret -name Boss
go run ./cmd/nexiqctl seed-demo
```

- [ ] **Step 7: Final verification and commit**

Run: `cd cloud && go build ./... && go vet ./... && go test ./...`

Expected: PASS across every package, no vet findings.

```bash
git add cloud/cmd/nexiqctl/ README.md
git commit -m "feat(cloud): add nexiqctl bootstrap CLI for the first master admin"
```

---

## Done when

- `go test ./...` passes in `cloud/`, including the eleven `httpmw` tenancy tests.
- A master admin created by `nexiqctl` can log in at the master host and is refused on a tenant subdomain.
- An org owner can log in on their own subdomain, and is refused on another org's subdomain and on the master host.
- `/healthz` reports the database connection.
- The server listens on 8788 and the README documents the Postgres prerequisite, the new port, and the bootstrap commands.

## Follow-on plans

1. **Devices and inventory** — `devices` table with the unassigned/shipped/active/retired lifecycle, master-admin registration and assignment endpoints, the pairing-code claim flow on Postgres.
2. **Remaining resource port** — playlists, media, groups, schedules, layouts, widgets, approvals, walls, mesh servers, play events, activity; delete `memory.go` once nothing references it.
3. **Node dev-server parity** — the same endpoint surface in `cloud/dev-server.mjs` (in-memory), `protocol/cloud-openapi.yaml` updated as the shared contract, port moved to 8788.
4. **Admin design system** — Tailwind v4 + shadcn/ui, AppShell rebuild, existing pages restyled.
5. **Admin multi-tenant UI** — subdomain detection, master-admin console, org Team page, role-gated navigation, M3-Expressive touches.

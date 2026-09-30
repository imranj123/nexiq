# 0011 — Row-level security keyed by settings, not by Postgres roles

Status: Accepted · Date: 2026-09-26 · Amends [0003](0003-tenant-isolation.md)

## Context

[0003](0003-tenant-isolation.md) planned three Postgres roles: an owner that runs migrations, a non-owner
app role that RLS applies to, and a privileged platform role for cross-tenant work. Building it in P5
ran into two facts:

- **Managed and hosted Postgres often can't create roles.** The development sandbox's login has
  neither superuser nor `CREATEROLE`, and several managed offerings restrict role management. A design
  that needs three roles would need a manual, per-environment DBA step.
- **The login owns the tables.** Migrations and the app use one login, so without `FORCE` the owner
  would bypass its own policies. Compose, CI and the kind smoke database also ran the app as the
  image's superuser (`POSTGRES_USER`), and a superuser bypasses RLS whatever the policy says.

## Decision

- **One login, not a superuser.** The cloud connects as an ordinary login (`nexiq`) that owns the
  schema.
  - Compose, CI and the chart's test database create it from an init script, beside the image's
    superuser.
  - `db.CheckRole` refuses to start as a superuser or a `BYPASSRLS` role outside development (it warns
    in development). The test harness refuses such a login always.
- **Every table with an `org_id` has RLS enabled and forced**, with one policy:
  - `tenant_isolation`: `USING/WITH CHECK (tenant_visible(org_id))`.
  - `tenant_visible(org)` is true when `org = current_setting('app.org_id', true)`, or when
    `current_setting('app.scope', true) = 'platform'`.
- **Tenant work** runs in a transaction on the tenant pool, after
  `set_config('app.org_id', $org, true)`: `store.inOrg`, and the `Content`/`ContentTx` helpers over
  sqlc. The setting is transaction-local, so it never leaks to the next borrower of a pooled
  connection.
- **Cross-tenant work** uses a second pool whose connections send `app.scope=platform` in the startup
  packet (`db.Options{Platform: true}`). Only sign-in, the device gateway, inventory, the platform
  console, jobs and migrations use it.
- **Fail closed.** With neither setting, every org table returns no rows and accepts no writes.
- **Checked by the schema tests** (`internal/db`):
  - Every `org_id` table has forced RLS and the policy.
  - Every foreign key between two org tables includes `org_id`.
  - With no org set, each table reads empty and refuses a cross-org insert.

## Consequences

- **What it guards against: logic bugs, not SQL injection.** A handler that forgets its `org_id` filter
  still sees only its own tenant. Code that can run arbitrary SQL on the tenant pool could set
  `app.scope` itself, but every query is parameterized (sqlc and pgx), and the platform setting is
  reachable only through the platform pool's connection string. A real role boundary can be added
  later without changing the policies: create the roles, and `GRANT` the tenant pool's role no way to
  change `app.scope`.
- **No DBA step per environment:** any Postgres 16 with one ordinary login works.
- **Operators must not run the cloud as a superuser.** The startup check makes that a refusal to
  start, not a silent loss of isolation.

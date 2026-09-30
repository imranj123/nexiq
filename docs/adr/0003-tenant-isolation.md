# 0003 — Tenant isolation in the schema: composite foreign keys plus forced RLS

Status: Accepted · Date: 2026-09-25 · Amended by [0011](0011-rls-by-settings.md): one ordinary login, with the tenant and platform scopes carried in settings instead of separate roles

## Context

Isolation was enforced only in handlers (`WHERE org_id = $1`), and content lived
in one generic JSONB table with no foreign keys, so a request could reference
another tenant's playlist or device and nothing in the database would object.

## Decision

- Every tenant table carries `org_id` and `UNIQUE (org_id, id)`; references
  are composite foreign keys `(org_id, x_id)`, so a cross-tenant reference
  cannot be stored at all.
- Row-level security is enabled and **forced** on every tenant table. The app
  connects as a non-owner role; the tenant is set per transaction with
  `set_config('app.org_id', $1, true)` (transaction-local — a session-level
  `SET` would leak across pooled connections). Policies fail closed when the
  setting is absent.
- Platform, sweeper and job code that must cross tenants uses a separate
  privileged pool, reachable only from designated packages.
- Tests connect as the non-superuser app role (superusers bypass RLS) and a
  schema test fails if any `org_id` table lacks forced RLS or composite keys.

## Consequences

Queries run inside a small transaction helper. Migrations must add policies for
each new table — the schema test enforces it.

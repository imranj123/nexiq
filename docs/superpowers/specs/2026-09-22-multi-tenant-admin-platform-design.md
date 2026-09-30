# Multi-Tenant Admin Platform & Design System — Design Spec

Date: 2026-09-22
Status: Approved for planning

## Overview

The NEXIQ admin (`apps/admin`) is a Vite + React SPA styled with hand-rolled
CSS, talking to one of two in-memory backends (`cloud/dev-server.mjs` for
dev, `cloud/internal` Go control plane, thinner). Both backends only ever
run a single hardcoded organization (`org_demo`). There is no org creation,
no cross-org (master admin) console, no subdomain-based tenant routing, no
persistence (everything resets on restart), and the `role` field on users
(`org_owner` / `workspace_editor`) exists but is never enforced.

This project turns the admin into a real multi-tenant product:

- A **shadcn/ui design system** (Tailwind v4) replaces the hand-rolled CSS,
  with an M3-Expressive visual layer borrowed from the mobile app's design
  language.
- A **master admin console** at `admin.<domain>` manages organizations, a
  cross-org device inventory, and other master admins.
- Each org is reachable at its own subdomain, `<org-slug>.<domain>`.
- The **Go control plane** becomes the persisted, production backend
  (PostgreSQL), reaching full feature parity with today's Node dev shim
  plus the new multi-tenancy features. The **Node dev-server** stays
  in-memory (fast local iteration) but gains the same new endpoints so the
  admin can be developed against either backend.

## Goals

- Master admin can create/edit/suspend organizations, register and assign
  devices, and manage other master admins.
- Org admins keep everything they have today (Displays, Content, Playlists,
  Layouts, Widgets, Schedule, Approvals, Walls, Mesh, Reports, Activity,
  Settings), reachable only at their own subdomain, restyled with shadcn/ui
  and M3-Expressive touches, plus a new Team page to invite org members.
- Auth and tenant isolation are real: password hashing, expiring sessions,
  and every request cross-checked against the resolved org.
- The Go backend is a complete, persisted implementation of the whole API
  surface (not just the new multi-tenancy pieces).

## Non-Goals

- No changes to `player/`, `daemon/`, `os/`, or `apps/mobile/` beyond what
  already exists (this spec is `apps/admin` + `cloud/` only).
- No SSO/OAuth — email + password only, matching today.
- No bulk/CSV device import — devices are registered one at a time (can be
  added later if needed).
- Node dev-server does not gain persistence; it stays in-memory by design
  (fast local dev/testing).

## Architecture

### Subdomain resolution & auth

`apps/admin` is a client-only SPA with no SSR/edge layer, and the backends
are plain HTTP servers — so tenant resolution happens client-side, not via
a reverse proxy:

1. On boot, the SPA reads `window.location.hostname`.
   - `admin.<domain>` (prod) / `admin.localhost:5173` (dev) → **master-admin
     mode**.
   - `<slug>.<domain>` (prod) / `<slug>.localhost:5173` (dev) → **org mode**
     for org `slug`.
2. The resolved slug (or master-admin flag) is sent on every API call as an
   `X-Org-Slug` header (omitted in master-admin mode).
3. The backend resolves the org from the slug and **cross-checks it against
   the authenticated session's actual org membership** — a valid org-user
   token presented on the wrong subdomain is rejected (401/403), never
   silently switched. Master-admin sessions bypass the org check and can
   act across all orgs; every cross-org action is written to the audit log
   with the acting master admin's identity.
4. Login is per-host: `<slug>.<domain>/login` only authenticates users
   belonging to that org; `admin.<domain>/login` only authenticates
   `master_admin` users.
5. Production requires a DNS wildcard (`*.<domain>`) pointed at the same
   deployed app — no new infra (no reverse proxy, no edge functions).

Auth moves from today's `sha256(password)` + in-memory bearer-token map to:

- **argon2id** password hashing.
- A persisted `sessions` table: opaque bearer token, `expires_at`,
  `last_seen_at`. Expired/revoked sessions are rejected server-side. Still
  a single opaque token (no JWT) — this is one backend, not a distributed
  set of services, so there's no need for self-contained/stateless tokens.

## Data model (PostgreSQL, Go backend)

Every existing Node-only resource is ported with the **same shape** it has
today in `cloud/dev-server.mjs` (loosely-typed `jsonb` payloads preserved
as-is), just with real foreign keys instead of a loose `org_id` string.

**New / core:**

```
organizations   id, name, slug (unique), status (active|suspended), created_at

users           id, org_id (nullable — null for master admins), email (unique),
                password_hash, name, role (master_admin|org_owner|workspace_editor),
                status (active|invited|disabled), created_at

sessions        id, user_id, token_hash, created_at, expires_at, last_seen_at

workspaces      id, org_id, name

devices         id, org_id (nullable = unassigned inventory), workspace_id (nullable),
                serial, model, name, status (unassigned|shipped|pairing|active|retired),
                pairing_code, device_token_hash, group_id (nullable),
                playlist_id (nullable), layout_id (nullable),
                tags (text[]), capabilities (text[]), telemetry (jsonb),
                online (bool), last_seen, created_at, registered_by (user_id)
```

`devices.status` is what makes the master-admin inventory work: a freshly
registered device has `org_id = null, status = 'unassigned'`. Master admin
either sets `status = 'shipped'` (ships it to a customer, who completes
today's pairing-code claim flow — which sets `org_id`/`workspace_id` and
flips status to `active`) or assigns `org_id` directly (`status = 'active'`
immediately, skipping the claim step).

**Ported 1:1 from `dev-server.mjs` (field names unchanged, `org_id` becomes
a real FK):**

```
device_groups   id, org_id, name, device_ids (uuid[])

playlists       id, org_id, name, status (draft|published), updated_at,
                items (jsonb)              -- [{id, kind, duration_sec, layout|url|checksum, asset_id}]

media           id, org_id, name, kind, url, size, tags (text[]), created_at

schedules       id, org_id, name, playlist_id, device_ids (uuid[]),
                days (int[]), start, end, timezone

layouts         id, org_id, name, template, is_template (bool), updated_at,
                zones (jsonb)              -- [{id, name, x, y, w, h, zone_type, fit_mode,
                                               playlist_id, media_id, widget_id, z_index}]

widgets         id, org_id, name, type, config (jsonb)

approvals       id, org_id, resource_type, resource_id, resource_name,
                status (pending|approved|rejected), requester, note, created_at

walls           id, org_id, name, rows, cols, bezel_mm, panels (jsonb)  -- [{row, col, device_id}]

mesh_servers    id, org_id, name, role (hub|site), url, status, consent (bool)

play_events     id, org_id, device_id, device_name, playlist_id, item_id,
                played_at, duration_sec

activity        id, org_id (nullable — null for cross-org master-admin actions,
                plus target_org_id when acting on a specific org), at, actor,
                action, target, detail
```

## API surface

`protocol/cloud-openapi.yaml` is the shared contract for both backends. New
endpoint groups, added to the existing spec:

- `POST /v1/orgs` `GET /v1/orgs` `GET/PATCH/DELETE /v1/orgs/:id` — master
  admin only.
- `GET /v1/orgs/by-slug/:slug` — unauthenticated, minimal (name/branding)
  for rendering a login page before auth.
- `POST /v1/devices/inventory` (register) `GET /v1/devices/inventory`
  (list across all orgs, filterable by status) `POST
  /v1/devices/:id/assign` — master admin only.
- `POST /v1/master-admins` `GET /v1/master-admins` — master admin only.
- `POST /v1/orgs/:id/invite-owner` — direct-credential or email-invite,
  per org creation choice.
- `POST /v1/team/invite` `GET /v1/team` `DELETE /v1/team/:userId` — org
  owner, scoped to their own org.

All existing endpoints (`/v1/devices`, `/v1/playlists`, ...) are unchanged
in shape, just enforced against the session's resolved org and (new) role.

## Master admin console (`admin.<domain>`)

- **Dashboard** — stat cards (Total Orgs, Active Devices, Devices Online %,
  New Orgs This Month) + an activations-over-time area chart.
- **Organizations** — table of all orgs; create (name, slug, then either a
  direct temp-password owner account or an email invite); edit (rename,
  change slug — warns that this changes the org's URL — suspend/reactivate,
  delete with confirmation); org detail (workspaces, device count, users).
- **Device inventory** — table across all orgs, filterable by status;
  register new device (serial/model); assign to org (direct bind or mark
  "shipped" for pairing-code claim); assignment history from the audit log.
- **Master admins** — manage who else has master-admin access.
- **Activity** — cross-org audit feed.

## Org admin console (`<org-slug>.<domain>`)

Today's routes (Displays, Content, Playlists, Layouts, Widgets, Schedule,
Approvals, Walls, Mesh, Reports, Activity, Settings), restyled, plus:

- **Team** (new) — org owner invites/manages `workspace_editor` members
  within their own org. No org creation or slug changes — master-admin
  only.
- Top stat-card row (Total Devices, Online Now, Active Playlists, Pending
  Approvals) with trend badges.

## Design system

Tailwind v4 + shadcn/ui installed fresh in `apps/admin` (nothing to migrate
away from). Scaffolded via the shadcn CLI around the same structure as the
provided reference screenshots: collapsible sidebar with grouped nav +
"Quick Create", stat-card row, area chart, tabbed data table — reskinned
with NEXIQ's own data instead of the shadcn demo's revenue/customers.

M3-Expressive is folded in as a **theming layer on top of shadcn
primitives**, not a parallel component set (the mobile `M3*` components are
Compose/RN-native and can't be ported directly):

- Primary actions: `rounded-full` pill buttons, echoing `M3Button`'s 56dp
  pill shape.
- Device/playlist lists: a small `ConnectedList` composition around
  shadcn's `Card`/`Table` with variable corner radii by row position,
  echoing `M3Row`'s grouped-list shape.
- Status (online/offline/pending): tonal `Badge` variants, echoing
  `M3Chip`.
- Brand color migrates from the current `--accent` CSS variable into
  shadcn's `--primary` token. Dark stays the default theme; light theme
  also supported.

## Local development ports

The Node dev-server moves off port 8787 to **8788** (`NEXIQ_API_ADDR`), and
the admin's `VITE_API_URL` follows. Port 8787 is occupied on the developer
machine by an unrelated local proxy; 8788 avoids the collision without
requiring machine-wide changes. `README.md` is updated to match.

Dev hosts: `admin.localhost:5173` (master admin), `<slug>.localhost:5173`
(org admin) — `*.localhost` auto-resolves to 127.0.0.1 with no hosts-file
edits.

## Testing strategy

No test infrastructure exists in the repo today. This project adds:

- **Go tests** for the security-critical paths: password hashing/session
  expiry, role enforcement (master admin vs org_owner vs workspace_editor),
  and org/tenant data isolation (an org A session must never read/write org
  B's rows, at the query layer, not just the API layer).
- No new frontend/e2e test tooling — the admin UI and full flows (org
  creation → device registration → assignment → pairing-code claim →
  subdomain login as org vs master admin) are verified by hand, running
  both backends and the admin locally.

## Phased implementation plan

1. **Schema & Postgres** — migrations for every table above.
2. **Go backend** — argon2 + sessions, org/device/workspace/role endpoints,
   full port of every Node-only resource, subdomain-aware org resolution,
   security-path tests.
3. **Node dev-server parity** — same new endpoints added to the in-memory
   shim; `protocol/cloud-openapi.yaml` updated as the shared contract.
4. **Admin design-system foundation** — Tailwind + shadcn install,
   AppShell/sidebar rebuild, restyle existing pages.
5. **Admin multi-tenant features** — subdomain detection, master-admin
   console, org Team page, role-gated nav, M3-flavored touches.
6. **Verification** — run both backends + admin locally, walk every new
   flow by hand.

## Risks / open questions

- **Slug changes**: renaming an org's slug changes its login URL; any
  bookmarked/shared subdomain link breaks. Master-admin UI must warn
  clearly before confirming.
- **Local wildcard DNS**: `*.localhost` auto-resolves in Chrome/Edge/
  Firefox on Windows without hosts-file edits — confirmed convention for
  dev, no further action needed.
- **Email invites**: sending real invite emails requires adding an SMTP/
  transactional-email dependency (e.g. Resend or nodemailer + a provider)
  that doesn't exist in the repo today — scoped as part of this project
  per the "both" onboarding decision, but is the one piece that adds an
  external service dependency.

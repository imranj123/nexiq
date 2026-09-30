# NEXIQ target architecture and product contract

**Status:** Architecture / product contract (documentation only)  
**Foundation:** Brother NEXIQ repository (`cloud/`, `apps/admin/`, `apps/mobile/`, `daemon/`, `player/`, `protocol/`)  
**Audience:** Engineering, product, and operations planning the migration from the legacy CURRENT (Node / Agent / Chromium) stack onto Brother.

---

## Architecture principle

**Brother's architecture is the technical foundation for NEXIQ.**

**NEXIQ customer-facing workflows and product behavior will be ported onto the Brother architecture rather than recreating the CURRENT Node/Agent/Chromium architecture.**

### What we are not creating

- A second cloud control plane
- A second device protocol
- A second publishing system (parallel to draft → publish → manifest)
- A second player architecture
- A second media architecture
- A compatibility layer that reimplements the CURRENT `/api/v1` backend or CURRENT database shapes

### What we are doing

Port required **NEXIQ product behavior** onto Brother's **existing primitives**: organizations, workspaces, menus, products, playlists, layouts, schedules, groups, S3 media, WebSocket devices, manifest delivery, nexiqd, and the Flutter player.

Implementation references (source of truth):

| Area | Location |
|------|----------|
| Cloud control plane | `cloud/` — Go binary `nexiq-cloud` (`api`, `gateway`, `worker`, `migrate`, `all`) |
| API contract | `protocol/cloud-openapi.yaml` (generated from `cloud/internal/api`) |
| Device protocol | `protocol/devicewire/` — WSS `/v1/connect`, manifest pull, `manifest_applied` |
| Org console | `apps/admin/` — org entry at `<slug>.<domain>` |
| Mobile | `apps/mobile/` — Expo, OpenAPI client from same spec |
| Daemon | `daemon/` — nexiqd on appliance |
| Player | `player/` — Flutter via nexiqd HTTP on `127.0.0.1:8090` |
| Schema | `cloud/internal/db/migrations/` (goose), RLS per ADR 0003 / 0011 |
| ADRs | `docs/adr/` |

---

## Target architecture (conceptual)

### Tenancy and fleet

```text
Organization
    ↓
Workspace  (= venue / branch / location)
    ↓
Screens / Devices
```

### Menu content

```text
Organization
    ↓
Menus
    ↓
Sections  (categories)
    ↓
Products  (items)
```

### What reaches the screen

```text
Menu (published)
    ↓
Playlist / Layout  (published; menu embedded as widget or slide)
    ↓
Schedule (+ optional device/group targets)
    ↓
Device / Group
    ↓
Manifest  (built for each device)
    ↓
nexiqd  (fetch, cache, apply)
    ↓
Flutter Player
```

### Device stack

```text
Cloud  →  WSS device protocol  →  nexiqd  →  Flutter Player
```

---

## CURRENT → target mapping

Legacy **CURRENT** refers to the prior NEXIQ product built on Node cloud, catalog/playback JSON, publications, Node Agent, and Chromium TV templates. **Target** is Brother + the product contracts below.

| CURRENT concept | Target (Brother / NEXIQ) | Brother equivalent | Already exists? | Product work? | Do not recreate CURRENT impl. |
|-----------------|--------------------------|--------------------|-----------------|---------------|--------------------------------|
| Organization | Organization | `organizations`, org host `<slug>.<domain>` | Yes | Onboarding/migration | Node tenancy tables |
| Region | *(none at this stage)* | — | No | Policy: use workspaces; no Region entity | `regions` table/API |
| Branch | Workspace | `workspaces`, `workspace_id` on devices | Yes | UX naming, migration mapping | `branches`, `membership_branches` |
| Catalog | Menu | `/v1/menus`, menu editor in `apps/admin` | Yes | Duplicate/restore, CSV, NEXIQ UX | `catalogs`, playback JSON |
| Category | Section | Menu `sections[]` with `product_id` refs | Yes | Mobile/HQ polish | Inline `categories[]` in playback |
| Menu item | Product | `/v1/products` (`price_cents`, description, `media_id`, `sold_out`) | Yes | Branch-specific sold-out if required | Items inside playback blob |
| Promo | Offer + menu styling + playlist/layout | `PUT …/products/{id}/offer`, board elements, zones | Partial | Map CURRENT promo UX | `playback.promos[]` only |
| Video | Motion + media + playlist/layout | `motion_id` on product, playlist video items, renditions (ADR 0013) | Partial | Placement parity with CURRENT TV | Agent-local video paths |
| Design | Menu `style` + layout | Menu presets/elements; layout templates/zones | Yes | Map CURRENT design enums; Mr Burger separate | `playback.design`, `templateId` |
| Display | Screen / device | `/v1/devices`, org console Screens | Yes | NEXIQ assignment UX | `displays.catalog_id` |
| Device (agent) | Device (nexiqd) | P-256 identity, WSS session | Yes | Re-enroll fleet | Agent UUID + `deviceSecret` |
| Publication | Publish + manifest | `POST …/publish`, manifest generation (worker/outbox) | Yes | Operator wording, status UX | `publications` table |
| Deployment | Manifest applied + fleet telemetry | `manifest_applied`, device telemetry, fleet reports | Yes | Map “delivery” dashboards | `device_deployments` lifecycle |
| Revision | Version / publish snapshot | Resource `version`, ETag, `If-Match`; published snapshot | Yes | History/restore UX | `content_revisions` |
| Schedule | Schedule + groups | `/v1/schedules`, `/v1/groups`, manifest `schedules[]` (`playlist_id` **or** `layout_id`) | Yes | NEXIQ menu dayparts: `NEXIQ · {menu} · {daypart}` layout schedules + `device.layout_id` default | CURRENT slot/fallback-revision UX only where different |
| Media | S3-compatible media | `/v1/media`, presigned delivery, optional `media-worker` | Yes | Migration from FS SHA256 store | Filesystem `media_objects` |
| Agent | nexiqd | `daemon/`, WSS + local player API | Yes | Buildroot fleet cutover | Node `agent/` |
| TV player | Flutter player | `player/`, `MenuBoard`, layout widgets | Yes | Mr Burger custom presentation | Chromium `public/display` |
| Pairing | Brother provisioning | Pairing code, claim link, BLE setup (ADR 0018) | Yes | Train ops on new codes/BLE | 6-char REST-only pairing |
| RBAC | Membership roles + workspace scope + approvals | owner/admin/publisher/editor/viewer; `workspace_ids`; approvals for playlist/layout | Yes | Map CURRENT role names/behaviors | CURRENT 4-role + branch tables |
| Attention center | Fleet + activity + onboarding semantics | Fleet report, device online state, activity log, org console | Partial | NEXIQ metrics/alerts UX | CURRENT `dashboard-attention.js` tables |
| Mobile HQ | Expo mobile operator workflows | `apps/mobile` today: auth, org, fleet, BLE setup | Partial | Full menu/publish/schedule parity (contract §11) | CURRENT mobile `/api/v1` client |
| CSV import | CSV → draft menu *(future)* | Admin has Shopify import tab, not CSV | No | API + validation + UX if retained | Port Node `catalog-csv` as-is |
| Campaign | Schedule / playlist / future abstraction | Schedules + groups; no `campaigns` entity | Partial | Product decision: campaigns vs schedules only | CURRENT `campaigns` table |

---

## Tenancy contract

### Definitions

- **Organization** — The customer company account. Multi-tenant isolation via composite FKs and forced RLS (`docs/adr/0003-tenant-isolation.md`, `cloud/README.md`).
- **Workspace** — **Venue / branch / location.** Named subdivision under an organization (`workspaces` table; API `/v1/workspaces`; UI in org settings and `WorkspaceSwitcher` in `apps/admin`).
- **Screen / device** — Belongs to an organization; may be assigned **`workspace_id`** on claim and via device PATCH (`apps/admin/src/features/org/displays.tsx`, `screen-detail.tsx`).

### Workspace-scoped users

Brother already supports:

- **`workspace_ids` on invites and member updates** — empty / omitted means **all workspaces** (`team.tsx` ScopePicker: *“None ticked: every workspace.”*).
- **Scoped visibility for devices** — members with listed workspaces see and manage **only screens in those workspaces**; others return **404** (`cloud/README.md`).

### Role mapping (intent, not duplicate CURRENT tables)

| CURRENT intent | Target behavior |
|----------------|-----------------|
| Head Office | Org-wide access — membership **without** workspace restriction (all workspaces). |
| Branch Manager | **Selected workspace(s)** on membership; publisher/editor/viewer as appropriate. |
| Regional Manager | **Multiple `workspace_ids`** on one membership (no Region entity). |
| Staff | Map to **editor** or **viewer**; sold-out and edit rights via Brother roles + policy, not CURRENT staff overlay tables. |

Use **Brother roles** (`owner`, `admin`, `publisher`, `editor`, `viewer`) and **workspace scope** only. Do **not** add CURRENT role names as a parallel authorization system.

### Region

**Do not introduce a Region entity at this stage.** Roll-ups that depended on regions in CURRENT must use **workspace naming/grouping conventions** or future product work.

### Future / product work (tenancy)

Document limitations rather than redesign tenancy now:

- Workspace scope today is **documented as device-oriented** (404 for out-of-scope screens). **Menus and products are org-scoped**, not workspace-scoped, in the current Brother implementation.
- If NEXIQ requires “this menu belongs to Branch A only,” that is **product/policy** (naming, schedules, access) or **future** `workspace_id` on menus — **not part of this contract’s schema changes.**
- **Branch-scoped sold-out** (CURRENT overlay) vs **product `sold_out`** (org-wide) may need a product decision and later model work.

---

## Menu contract

NEXIQ menus are **Brother menus** and **products**. Do **not** recreate CURRENT `catalogs` or **playback JSON**.

### Model

```text
Organization → Menu → Sections → Products
```

- **Multiple menus** — `/v1/menus` (list, create, edit, delete with version).
- **Sections / categories** — Menu `sections[]` (name + ordered product references).
- **Products / items** — `/v1/products` with name, description, `price_cents`, `currency`, allergens, nutrition fields as implemented.
- **Prices** — `price_cents`, optional compare-at, per-product `currency`.
- **Descriptions** — Product description (and menu/board copy via style/elements).
- **Images** — `media_id` on product (library via `/v1/media`).
- **Sold-out** — `sold_out` on product; player shows sold-out state (`player/lib/widgets/menu_board.dart`).
- **Ordering** — Section item order in menu PATCH body; UI may need drag-and-drop polish.
- **Menu styling / branding** — Menu `style` (presets, colors, typography, density, board `elements`) in org console (`menus.tsx`).
- **Publishing** — Draft edits via PATCH; live on screens via `POST /v1/menus/{id}/publish` with `If-Match` / ETag.

### Promos

Map to Brother capabilities:

- **Product offers** — `PUT /v1/products/{id}/offer` (label, kind, amount).
- **Visual promos** — Menu board elements (badge, bar, etc.) and layout zones.
- **Signage-style promos** — Published **playlists** or **layouts** with media zones.

Do not recreate CURRENT `playback.promos[]` as a separate blob.

### Videos

Map to:

- **Product motion** — `motion_id` on product.
- **Playlist / layout** — Video slides and zone playlists; renditions per board via media pipeline (ADR 0013, optional **media-worker**).

Player renders video in playlist/layout contexts (`player/`); full parity with CURRENT “promo rail + video placement” may need **player + UX** work, not a second content system.

---

## Menu → screen contract

### Customer-facing NEXIQ concept

Operators should think:

```text
MENU → SELECT SCREEN(S) → OPTIONAL SCHEDULE → PUBLISH → SCREEN RECEIVES MANIFEST → SCREEN PLAYS CONTENT
```

**Example (operator language):** *“Show Lunch Menu on Screen 1 from 11:00 to 15:00.”*

### Internal implementation (Brother primitives)

```text
Menu (published)
  → Playlist and/or Layout (published; menu widget or embedded menu JSON)
  → Schedule (optional; device and/or group targets, timezone)
  → Device / Group
  → Manifest
  → nexiqd → Flutter Player
```

Today’s org console exposes lower-level steps explicitly (Playlists, Layouts, Schedule, per-device “What it shows” — `playlist_id`, `layout_id`, `group_id`, `workspace_id` in `screen-detail.tsx`). **NEXIQ HQ must not unnecessarily expose playlist/layout wiring** in the primary workflow; that is **Phase 3 product work** (wizard or automation behind “Choose menu → Choose screens → When → Publish”).

### Operator outcomes (contract)

Future NEXIQ operator experience must make it easy to:

1. Choose a **menu**.
2. Choose **one or more screens** (respecting workspace scope).
3. Choose **when** it should play (always-on vs scheduled slots).
4. **Publish** (with appropriate role/approval).
5. See whether screens **received and applied** the manifest (fleet/telemetry — not CURRENT deployment enums).

**Not in scope for this document:** implementing that UI.

### Scheduling example (internal)

| Operator says | Brother building blocks |
|---------------|-------------------------|
| Lunch 11:00–15:00 | Schedule row: playlist/layout for Lunch Menu, `start`/`end`, days, timezone |
| Dinner 15:00–22:00 | Second schedule row targeting same device(s) or group |
| Overnight | `end` before `start` → runs past midnight (UI + protocol documented) |
| Fallback | Device **default** target in manifest when no schedule matches (`devicewire.Manifest.Default`) |

---

## Publishing contract

Use **Brother’s publishing model only**. Do **not** recreate CURRENT `content_revisions`, `publications`, or `device_deployments`.

### Mechanisms (existing)

| Step | Brother behavior |
|------|------------------|
| Draft | Unpublished resources; PATCH saves draft |
| Save | PATCH with **`If-Match`** / ETag → **412 `version_conflict`** on clash |
| Publish | `POST …/publish` on menus, playlists, layouts (role-gated) |
| Approval | Editors request approval for **playlist** and **layout**; approver publishes pinned version (`cloud/README.md`, `/v1/approvals`) |
| Live on screens | **Published snapshots** embedded in **per-device manifest** |
| Device pull | WSS `manifest_available` → `GET /v1/device/manifest` |
| Ack | **`manifest_applied`** |
| Telemetry | Status, metrics, **proof-of-play** (`pop_batch` / `pop_ack`) where enabled |
| Offline | nexiqd keeps **last good manifest** on data partition (`daemon/internal/manifest`) |

### Product behavior to preserve

```text
DRAFT → SAVE → PUBLISH → MANIFEST GENERATED → DEVICE RECEIVES → DEVICE APPLIES → OPERATOR CAN SEE STATUS
```

- **Unsaved changes** — Client-side dirty state + navigation guards (org console pattern); mobile must adopt same semantics.
- **No accidental live edits** — Screens show **last published** until republish; `has_unpublished_changes` on published resources.
- **Idempotency** — `Idempotency-Key` on POSTs (24h) per `cloud/README.md`.

### Gap (future product work)

**Restore previous published content / content rollback** is **not** a first-class Brother operator workflow today (unlike CURRENT agent rollback). Recovery is **republish** prior content or change default/schedule. Treat **restore previous publish** as **Phase 5+** product work — **do not** reintroduce CURRENT deployment tables to implement it.

### Menus vs approvals

Approvals in OpenAPI are typed for **playlist** and **layout**. **Menus** can be published by roles with publish permission in the current admin UI. If NEXIQ requires editors to never publish menus directly, align with **approval policy** in a later product change — not a second publishing system.

---

## Scheduling contract

Use Brother **schedules** and **groups** (`/v1/schedules`, `/v1/groups`; org console `schedule.tsx`).

| Capability | Brother support |
|------------|-----------------|
| Schedule creation | Name, days, start/end, timezone, **playlist_id** |
| Device targets | Device IDs on schedule |
| Group targets | Group IDs on schedule; groups contain device lists |
| Timezone | Per schedule or device default |
| Overnight | End before start → past midnight (UI hint + manifest rules) |
| Default / fallback | Device `playlist_id` / `layout_id` → manifest **`default`** target |
| Multiple schedules | Multiple rows; cloud resolves into manifest `schedules[]` |
| Menu changes during day | Different schedules pointing at different playlists/layouts tied to published menus |

**Operator mental model:** time windows and menu names — not “create playlist A, layout B, widget C” in the primary flow (see § Menu → screen).

---

## Device contract

### Target stack

```text
Cloud → WSS (/v1/connect, subprotocol nexiq.v1) → nexiqd → Flutter Player
```

### Required capabilities (Brother)

| Capability | Implementation |
|------------|----------------|
| Authenticated identity | ECDSA P-256 key, device id from public key (ADR 0006, 0012) |
| Persistent session | WebSocket; reconnect on `goaway` / close codes |
| Manifest | Pull model; `manifest_available` → GET manifest |
| Offline playback | Cached manifest + assets on device |
| Local asset cache | nexiqd asset store; verified by checksum |
| Last-known-good | Last valid `manifest.json` on data partition |
| Heartbeat / telemetry | WS status/metrics/events |
| Application ack | `manifest_applied` |
| Proof of play | `pop_batch` / `pop_ack` where configured |

### Not part of target architecture

- Node **Agent**
- REST **polling** for desired state
- **`deviceSecret`**
- **Chromium** kiosk / **`public/display`**
- CURRENT **template registry** (`templateId`, JS/CSS templates on TV)

Provisioning: **pairing codes**, **claim links**, **BLE setup** (mobile + nexiqd) — not legacy REST-only enrollment.

---

## Media contract

### Target pipeline

```text
Cloud → S3-compatible object storage → presigned / device asset URLs → device cache
```

- Uploads and delivery per **ADR 0013** (`docs/adr/0013-media-pipeline.md`).
- Development stack uses S3-compatible storage in `compose.yaml`; production expects a bucket and (recommended) separate content domain (`deploy/README.md`).

### Explicitly out of scope for target

- CURRENT **filesystem SHA256** media on cloud disk
- CURRENT authenticated **`/media/:sha256/content`** Bearer pattern as the primary delivery model

**Media migration** from CURRENT to Brother buckets is a **separate migration task** (Phase 7).

**Video transcoding / board-specific renditions** may require the **`media-worker`** process (ffmpeg) in addition to API — plan capacity when NEXIQ uses product video heavily.

---

## Mobile contract

Mobile is a **primary NEXIQ operator client** alongside the org web console.

### Already in Brother mobile (`apps/mobile/README.md`)

- Login, MFA, organization selection and switching
- Fleet list, device detail (online/offline, basic ops)
- **BLE provisioning / setup** (with SoftAP fallback)
- Account / org / sign out

These remain; BLE setup is an **addition** for field install, not a replacement for cloud-side management.

### Mobile product contract (to be built — not this task)

NEXIQ operator functionality **must eventually** include:

- Workspace selection / scoped fleet
- Menu list, create, edit
- Section/category editing
- Product editing, images, **sold-out**
- Media picker (library upload/select)
- Menu styling (within Brother menu model)
- **Publish**
- Screen assignment (menu → screens, simplified)
- Scheduling (read/edit slots)
- Delivery/status (manifest version, applied state)
- Team visibility (within role)
- Audit / activity
- Attention / operational status where appropriate

Implementation uses **`protocol/cloud-openapi.yaml`** generated client (`apps/mobile/src/lib/api/`) — **not** CURRENT `/api/v1`.

---

## CSV contract

**CURRENT CSV import remains a required candidate feature** until product explicitly retires it.

### Target behavior (future)

```text
CSV → validate → preview → import into draft menu → operator reviews → publish
```

- Brother admin today offers **Shopify** catalog sync on the Menu import tab — **not** CSV.
- **Do not invent a CSV API in this contract.** Backend/API design is **future engineering** (Phase 5).
- Imported data must land in **menus / sections / products**, not playback JSON.

---

## Attention center contract

### Customer-facing concept

Operators need actionable visibility into issues such as:

- Offline screens
- Never paired / unclaimed devices
- Unpublished changes waiting to go live
- Screens not on latest **applied** manifest
- Provisioning / clone / setup problems
- Other fleet or content problems

### Target implementation direction

Use **Brother primitives**:

- Device **online** / **last_seen**, fleet reports (`useFleetReport` in org console)
- **Activity** log (`/activity`)
- Onboarding / claim flows on Screens
- Manifest version vs **`manifest_applied`** telemetry
- Org console stat cards and filters

Do **not** recreate CURRENT attention-center **database tables** or Node-specific metrics.

**Implementation** of a unified NEXIQ “Attention” experience is **Phase 3** — this document only defines the contract.

---

## Mr Burger contract

- **Do not** port CURRENT Chromium **template registry** or modify legacy Mr Burger assets in CURRENT repos.
- **Target:** Brother **manifest** → **menu widget** (or extended widget type) with manifest menu JSON → **Flutter** custom **presentation** (Mr Burger look/behavior).
- **No** separate device protocol, **no** second content system, **no** Cloud architecture fork.
- Extended styling can live in open **`style` / widget `config` maps** without protocol version changes if presentation stays manifest-driven.
- **Implementation** is **Phase 6** — player-first work; minimum path identified in feasibility study: extend **`MenuBoard`** or new widget type in `player/`.

---

## RBAC contract

### CURRENT → target (behavior, not duplicate tables)

| CURRENT | Target |
|---------|--------|
| Head Office | `owner` / `admin` without workspace restriction |
| Regional Manager | `admin` or `publisher` with **multiple `workspace_ids`** |
| Branch Manager | `publisher` / `editor` with **one or few `workspace_ids`** |
| Staff | `editor` / `viewer`; sold-out/edit per `internal/authz` policy |

Brother roles: **`owner`, `admin`, `publisher`, `editor`, `viewer`** (`apps/admin/src/lib/permissions.ts`). Server enforces every operation (`internal/authz`, matrix tests).

**Approval workflow:** editors submit; publishers (or admins) approve **playlist/layout** publishes. Extend policy for menus if product requires.

**Gaps for later implementation:**

- Exact mapping table for CURRENT customers trained on old role names (documentation/training).
- Staff-only sold-out without org-wide product flag (see tenancy future work).
- Mobile RBAC parity screens.

---

## Features to leave behind

Architecture and implementations **must not** be ported:

- Node cloud / Express **`/api/v1`**
- Node **Agent** / REST device polling
- **`deviceSecret`**
- **playback JSON** blob storage
- Chromium **TV player** / **`public/display`**
- CURRENT **template registry**
- Filesystem **SHA256** media server on cloud disk
- **`content_revisions`**, **`publications`**, **`device_deployments`** tables
- **`display.catalog_id`**
- CURRENT **HQ** static app (`hq-web`)
- CURRENT **Admin** static app (`admin-web` for legacy platform)
- CURRENT **mobile** REST client against legacy API

**Preserve product behavior, not CURRENT implementation.**

---

## Features to preserve (customer-visible)

NEXIQ must retain these **behaviors** on Brother:

- Menu editing (sections, products, prices, descriptions, images)
- **Sold-out**
- **Multiple menus**
- **Scheduled menus** on screens
- **Screen assignment** and fleet visibility
- **Publish / go-live** with clear draft vs live
- **Deployment visibility** (received/applied — manifest/telemetry semantics)
- **Branch/workspace isolation** for managers
- **RBAC**
- **Mobile operator** workflows (primary client)
- **CSV import** (if product confirms)
- **Attention / operational** visibility
- **Version / history** visibility (within Brother versioning model)
- **Content recovery / rollback** (conceptually — via future “restore publish” UX)
- **Mr Burger** presentation on TV (Flutter, not Chromium)

---

## Production principles

**Production deployment is not part of this task.** No deployment files or infrastructure changes are implied here.

### Initial production direction (reference)

Target first environment aligns with feasibility for a **single VPS** (e.g. Hostinger) plus:

| Required direction | Notes |
|--------------------|--------|
| PostgreSQL 16 | RLS app role; migrate via `nexiq-cloud migrate` |
| S3-compatible storage | Media + worker input (ADR 0013) |
| Brother cloud | `api` + **`gateway`** + **`worker`** (or `all` for smallest footprint) |
| WSS | **`devices.<domain>`** route to gateway |
| Reverse proxy + TLS | `admin.`, `app.`, `api.`, `<slug>.`, `devices.` |
| SMTP | Required outside development (`NEXIQ_SMTP_URL`) |
| Secrets | `NEXIQ_DATA_KEY`, `NEXIQ_BASE_DOMAIN`, etc. (`cloud/README.md`) |

| Optional / later scale | Notes |
|------------------------|--------|
| Kubernetes + Helm | Documented in `deploy/README.md`; not mandatory for first VPS |
| Stripe / Turnstile | Billing/signup when product enables |
| media-worker | When video transcoding required |
| CDN content domain | Recommended for isolation; can phase in |

---

## Phased implementation roadmap

### PHASE 0 — Architecture / product contract

- **This document** — agreed mapping, contracts, and non-goals.

### PHASE 1 — Brother baseline validation

Cloud, database, object storage, API, gateway, worker, simulator or real device, sign-in, organization, workspace, one claimed device.

### PHASE 2 — Core NEXIQ content loop

Menu, sections, products, publish, playlist/layout wiring, screen assignment, schedule, manifest, device playback.

### PHASE 3 — HQ operator experience

NEXIQ menu workflow, screen assignment UX, scheduling UX, delivery/status, attention center, RBAC/workspaces.

### PHASE 4 — Mobile operator parity

Menu editing, products, sold-out, media, publish, assignment, schedules.

### PHASE 5 — NEXIQ product features

CSV, promos, videos, history, restore previous publish, campaigns if required.

### PHASE 6 — Mr Burger Flutter presentation

Custom player presentation on existing manifest menu data.

### PHASE 7 — Migration

Organizations, users, workspaces, menus, products, media, device re-enrollment.

### PHASE 8 — Production validation

Staging, load, security, backup/restore drills on Brother stack.

### PHASE 9 — Production cutover

Fleet reprovision, DNS, customer comms, decommission legacy CURRENT stack.

---

## Document maintenance

When Brother implementation changes (OpenAPI, manifest schema, menu publish rules), update this contract in the same PR as the code change, or file a follow-up doc revision. Generated API truth remains **`protocol/cloud-openapi.yaml`** and **`protocol/devicewire`**.

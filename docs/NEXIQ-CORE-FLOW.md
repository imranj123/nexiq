# NEXIQ core flow — engineering reference

This document records the **canonical Brother implementation path** for getting a published restaurant menu onto a screen, validated by automated tests in this repository. It implements the contract in [NEXIQ-TARGET-ARCHITECTURE.md](./NEXIQ-TARGET-ARCHITECTURE.md).

**Proof tests (run with Postgres):**

| Test | Package | What it proves |
|------|---------|----------------|
| `TestNEXIQCoreMenuToScreenManifest` | `cloud/internal/api` | Full API + `manifest.Build` + `manifest_available` |
| `TestNEXIQCoreFlowSafetyCases` | `cloud/internal/api` | ETag conflict, draft schedule exclusion, unpublished menu |
| `TestNEXIQCoreMenuDeviceWebSocketEndToEnd` | `cloud/internal/app` | WSS claim, manifest GET, `manifest_applied`, device status |
| `TestAMenuPublishesTheProductTheScreenShows` | `cloud/internal/api` | Menu publish + product sold-out propagation |
| `TestPublishedLayoutsReachScreens` | `cloud/internal/api` | Layout + widget on manifest |
| `TestSchedulesReachScreensThroughGroups` | `cloud/internal/api` | Schedules + timezone in manifest |
| `TestScheduleLayoutTarget` | `cloud/internal/api` | Layout schedule targets + publish guards |
| `TestResolveLayoutSchedule` | `daemon/internal/schedule` | Active layout schedule overrides default |
| `TestDeviceEndToEndAcrossTwoGatewayReplicas` | `cloud/internal/app` | Generic device delivery path |
| `menu_board_test.dart` | `player/test` | Flutter `MenuBoard` renders section/item/price/sold-out |

```bash
task dev:deps
task test:cloud
task test:player   # requires Flutter SDK
```

---

## Discrepancy vs operator wording (important)

The **target architecture document** describes operator intent as *“Menu → screens → schedule → publish.”* The **implemented Brother mechanics** are:

| Operator concept | Brother primitive |
|------------------|-------------------|
| Menu on screen (primary) | **Published layout** whose zone references a **menu widget** (`type: menu`, `config.menu_id`) → assign **`layout_id`** on device |
| Fallback when no schedule matches | **`playlist_id`** on device (published playlist) — used when no layout default applies; **layout takes precedence over playlist** for `default` target |
| Time window (full menu board) | **Schedule** with **`layout_id`** → published menu layout (NEXIQ dayparts) |
| Time window (generic Brother content) | **Schedule** with **`playlist_id`** → published playlist (unchanged) |
| Menu JSON on device | Embedded in **`manifest.widgets[].config.menu`** when menu is **published** (see `cloud/internal/manifest/manifest.go`) |

**Task 6 + scheduling batch (implemented):** Schedules may target **`layout_id`** or **`playlist_id`** (exactly one). Cloud emits `schedules[].target.kind` of **`layout`** or **`playlist`**. NEXIQ HQ scheduled Go Live sets **`device.layout_id`** (default/fallback) and upserts one **`schedule.layout_id`** per named daypart (`NEXIQ · {menu} · {daypart}`) — no daypart playlist workaround.

**Implication for NEXIQ operators:** All-the-time menu → **`device.layout_id`** only (NEXIQ-managed layout daypart schedules removed). Scheduled menu → default layout between windows; each daypart window → its own layout schedule row targeting the same published menu layout. Generic **`playlist_id`** schedules are unchanged.

The integration test `TestNEXIQCoreMenuToScreenManifest` still proves playlist-based schedules alongside layout defaults; see **`TestScheduleLayoutTarget`** for layout schedule targets + menu embed.

---

## Canonical flow (implementation order)

### 1. Organization and workspace

- Organization exists (`organizations`, org host `<slug>.<domain>`).
- Create workspace (venue): `POST /v1/workspaces` with `{"name":"Colombo Branch"}`.
- On claim or later: `PATCH /v1/devices/{id}` with `workspace_id`.

**Files:** `cloud/internal/api` (workspaces handlers), `apps/admin/src/features/org/settings.tsx`, `team.tsx` (membership `workspace_ids`).

### 2. Products

```http
POST /v1/products
{"name":"Classic Burger","description":"…","price_cents":120000,"currency":"LKR"}
POST /v1/products
{"name":"Cola","price_cents":35000,"currency":"LKR"}
```

Optional: `PUT /v1/products/{id}/offer`, `PATCH` for `sold_out`, `media_id`, `motion_id`.

**Files:** `cloud/internal/api/content_menus.go`, `cloud/sql/queries/menus.sql`.

### 3. Menu (draft)

```http
POST /v1/menus
{
  "name": "Main Menu",
  "sections": [
    {"name": "Burgers", "items": [{"product_id": "<burger_id>"}]},
    {"name": "Drinks", "items": [{"product_id": "<cola_id>"}]}
  ]
}
```

Save changes: `PATCH /v1/menus/{id}` with `If-Match: "<version>"` (ETag).

**Files:** `apps/admin/src/features/org/menus.tsx`, `content_menus.go`.

### 4. Publish menu

```http
POST /v1/menus/{id}/publish
If-Match: "<version>"
```

- Sets `status: published`, stores **`published`** JSON snapshot (sections with resolved product fields).
- Triggers org push → devices receive `manifest_available` when content affecting them changes.

**Do not** add CURRENT-style `publications` or `content_revisions`.

### 5. Menu widget (live component)

```http
POST /v1/widgets
{
  "name": "Main Menu Board",
  "type": "menu",
  "config": {"menu_id": "<menu_id>"}
}
```

Widgets are **live** (not separately published). Manifest builder resolves `menu_id` → embeds published snapshot into `config.menu` (`manifest/build.go`).

### 6. Layout (draft → publish)

```http
POST /v1/layouts
{
  "name": "Main Menu Screen",
  "zones": [{
    "id": "full", "name": "Menu",
    "x": 0, "y": 0, "w": 100, "h": 100,
    "zone_type": "widget",
    "widget_id": "<widget_id>"
  }]
}
POST /v1/layouts/{id}/publish
```

Assign: `PATCH /v1/devices/{id}` with `"layout_id": "<layout_id>"`.

**Layout overrides playlist** for the manifest **`default`** target when both are set (`manifest/build.go`).

### 7. Fallback playlist (optional)

```http
POST /v1/playlists
{"name":"After Hours","items":[{"layout":{"title":"Closed"},"duration_sec":5}]}
POST /v1/playlists/{id}/publish
PATCH /v1/devices/{id} {"playlist_id":"<playlist_id>"}
```

Used as **`default`** only when **no published layout** is assigned; with a published layout assigned, **`default.kind` is `layout`**.

### 8. Schedule (optional)

**Playlist schedule (generic Brother content):**

```http
POST /v1/schedules
{
  "name": "Promo loop",
  "playlist_id": "<published_playlist_id>",
  "days": [0,1,2,3,4,5,6],
  "start": "11:00",
  "end": "15:00",
  "timezone": "Asia/Colombo",
  "device_ids": ["<device_id>"]
}
```

**Layout schedule (NEXIQ menu daypart — full menu board):**

```http
POST /v1/schedules
{
  "name": "NEXIQ · Lunch Menu",
  "layout_id": "<published_menu_layout_id>",
  "days": [1,2,3,4,5],
  "start": "11:00",
  "end": "15:00",
  "timezone": "Asia/Colombo",
  "device_ids": ["<device_id>"]
}
```

- Exactly one of **`playlist_id`** or **`layout_id`** (400 if both or neither).
- **`layout_id`** must be **published** before create (409 otherwise).
- End before start → overnight (UI + protocol).
- Manifest `schedules[]` uses `target.kind: playlist` or `target.kind: layout`.
- Unpublished targets are omitted from the manifest (playlist or layout).

**NEXIQ HQ:** `goLiveMenuToScreens(..., "scheduled", …)` → `ensurePublishedMenuLayout` + upsert schedule with **`layout_id`** (`apps/admin/src/features/org/menu-go-live.ts`).

**Files:** `cloud/internal/api/content_screens.go`, `cloud/internal/manifest/manifest.go`, `apps/admin/src/features/org/menu-screens.tsx`.

### 9. Device claim

```http
POST /v1/devices/claim
{"pairing_code":"…","name":"Test Screen","workspace_id":"<workspace_id>"}
```

Or BLE/setup flow (`daemon/`, ADR 0018). Device speaks WSS `wss://devices.<domain>/v1/connect` (subprotocol `nexiq.v1`).

### 10. Manifest generation

- Worker/outbox notifies device: **`manifest_available`**.
- Device: `GET /v1/device/manifest` with bearer token + optional `If-None-Match`.
- Cloud builds manifest: `manifest.Build` → `internal/devicegw` serves it.

**Key manifest fields for menu proof:**

```json
{
  "default": {"kind": "layout", "ref": "<layout_id>"},
  "layouts": { "<layout_id>": { "zones": [{ "content": {"kind": "widget", "ref": "<widget_id>"} }] } },
  "widgets": {
    "<widget_id>": {
      "type": "menu",
      "config": {
        "menu_id": "<menu_id>",
        "menu": {
          "name": "Main Menu",
          "sections": [
            {"name": "Burgers", "items": [{"name": "Classic Burger", "price_cents": 120000, "currency": "LKR"}]}
          ]
        }
      }
    }
  },
  "schedules": [
    {"start": "11:00", "end": "15:00", "timezone": "Asia/Colombo", "target": {"kind": "layout", "ref": "<lunch_layout_id>"}}
  ],
  "playlists": { … },
  "assets": { … }
}
```

Schema: `protocol/devicewire/schemas/manifest.schema.json`, validated in tests via `wiretest.Manifest`.

### 11. Device apply and status

- Device sends **`manifest_applied`** with manifest version.
- API exposes `applied_manifest_version`, `manifest_status` on `GET /v1/devices/{id}`.

**Files:** `daemon/internal/agent`, `daemon/internal/manifest`, `protocol/devicewire/README.md`.

### 12. Player rendering

- nexiqd exposes program to Flutter on `127.0.0.1:8090`.
- Layout zones with `widget.type == menu` render `MenuBoard` (`player/lib/widgets/layout_slide.dart`, `menu_board.dart`).
- Unit test: `player/test/menu_board_test.dart`.

---

## Endpoints summary

| Step | Method | Path |
|------|--------|------|
| Workspace | POST | `/v1/workspaces` |
| Product | POST | `/v1/products` |
| Menu draft | POST/PATCH | `/v1/menus`, `/v1/menus/{id}` |
| Menu publish | POST | `/v1/menus/{id}/publish` |
| Widget | POST | `/v1/widgets` |
| Layout | POST/PATCH | `/v1/layouts`, `/v1/layouts/{id}` |
| Layout publish | POST | `/v1/layouts/{id}/publish` |
| Playlist | POST | `/v1/playlists` |
| Playlist publish | POST | `/v1/playlists/{id}/publish` |
| Schedule | POST/PATCH | `/v1/schedules`, `/v1/schedules/{id}` |
| Device assign | PATCH | `/v1/devices/{id}` |
| Claim | POST | `/v1/devices/claim` |
| Device manifest | GET | `/v1/device/manifest` (device token) |
| Device status | GET | `/v1/devices/{id}` |

---

## Offline / last-known-good

- **Implementation:** `daemon/internal/manifest` — persists `manifest.json` on data partition; invalid/torn files ignored; fetch uses bearer token (`manifest_test.go`).
- **Full disconnect simulation** requires running `nexiqd` or `nexiq-sim` locally; not duplicated in API tests.

---

## Safety behaviors (existing)

| Case | Behavior |
|------|----------|
| Stale `If-Match` | **412** `version_conflict` |
| Draft playlist/layout on device | **Not** in manifest `default` / schedule targets |
| Unpublished menu on widget | Widget present; **`config.menu` omitted** |
| Content in use | **409** `in_use` on delete |
| Draft schedule + draft playlist | Schedule **omitted** from manifest |

---

## Local device simulation

```bash
task dev:deps && task dev:seed && task dev:cloud
task dev:sim    # nexiq-sim, pairing codes at http://127.0.0.1:7070/devices
```

Claim via org console or `POST /v1/devices/claim` with code from sim status API.

---

## Brother scheduler (as implemented — inspect before changing)

| Topic | Behavior (source) |
|-------|-------------------|
| API | `POST/PATCH/DELETE /v1/schedules`, `GET /v1/schedules` — `cloud/internal/api/content_screens.go` |
| Model | `schedules` row: **`playlist_id` XOR `layout_id`**, `days[]` (0=Sun), `start_time`, `end_time`, `timezone` (IANA) |
| Targets | `device_ids` and/or `group_ids` via join tables; `setScheduleTargets` + `targetDevices` (RBAC) |
| Publish guard | **Layout** schedules require a **published** layout at create/update; **playlist** schedules require existing playlist |
| Manifest | Each schedule → `manifest.schedules[]` with `target.kind = playlist` **or** `layout` — `manifest.go` |
| Default vs schedule | `daemon/internal/schedule`: active schedule **overrides** `manifest.default`; otherwise default layout/playlist on device |
| Conflicts | No server-side overlap rejection for generic schedules; `Resolve` picks device-scoped over group, then latest start, then lower id |
| Overnight | `end` before `start` runs past midnight; `start == end` = whole day (`schedule.go` comments + tests) |
| Timezone | Per-schedule `timezone`, else device timezone from manifest, else UTC |
| Push | Create/update/delete schedule calls `push.PushOrg` (manifest refresh signal) |
| Admin UI | Full CRUD: `apps/admin/src/features/org/schedule.tsx` |

NEXIQ menu dayparts use **`layout_id` schedules** with deterministic names `NEXIQ · {menu} · {daypart}`. Generic Brother **`playlist_id` schedules are unchanged**.

---

## NEXIQ operator flow (HQ — Tasks 3–6)

Operators use the org console without configuring widgets, layouts, or playlists manually.

| Step (operator) | Where in HQ | What Brother does internally |
|-----------------|-------------|------------------------------|
| Open a **published** menu | `Menus` → menu board | — |
| **Show on screens** | `/menu/:id/screens` (`MenuScreensPage`) | — |
| Filter **screens** by workspace | Workspace dropdown | `GET /v1/devices?workspace_id=…` (server enforces membership) |
| **When** (all the time vs dayparts) | Same page | See modes below |
| **Go live** | Primary button | Atomic validation; no fake “Live” |
| **Delivery status** | Right-hand panel + bounded poll | `screenDeliveryStatus()` on device fields |

**Operator mental model:**

```text
Menu → Select Screens → Dayparts (optional) → Go Live → Manifest → Device Applied
```

### DEFAULT (All the time)

```text
Published menu → menu widget → layout (published) → PATCH device.layout_id → manifest.default (layout)
```

Also **deletes** NEXIQ-managed **layout** daypart schedules for this menu (does not delete generic playlist schedules or legacy `NEXIQ · Schedule · {menu}` playlist rows).

### DAYPARTS (Scheduled)

```text
Published menu
  → ensure menu widget + published layout (reuse NEXIQ · {menu})
  → PATCH device.layout_id on selected screens (default / fallback between windows)
  → for each daypart:
        schedule NEXIQ · {menu} · {daypart}
        layout_id = published menu layout
        device_ids, shared days, start/end, timezone
  → delete stale NEXIQ layout schedules for this menu not in the current daypart list
  → manifest: default layout + schedules[] with target.kind = layout
  → outside all windows: default layout plays (same published menu when default is this menu)
```

**Overlap:** HQ **rejects** overlapping dayparts in one Go Live plan. Warnings only for overlap with **non–NEXIQ-managed** schedules on the same screens (Brother priority rules still apply at runtime).

**Legacy:** Pre–Task 6 schedules named `NEXIQ · {menu}` (single layout) or `NEXIQ · Schedule · {menu}` (playlist) are **not** auto-deleted except the single-name layout row when superseded by daypart names. Operators may remove old playlist schedules manually in **Schedule**.

**Publish safety:** Draft / `has_unpublished_changes` menus blocked; layout must be published before `layout_id` schedule create (409).

**Delivery status:** unchanged — Applied only when device reports matching manifest version.

**Source:** `menu-screens.tsx`, `menu-go-live.ts`, `menu-nexiq-schedules.ts`, `menu-screen-assignment.ts`, `menu-schedule-validation.ts`, `device-delivery-status.ts`.

---

## Menu content parity (Admin — Brother primitives)

Operators manage menus without configuring playlists, widgets, or manifests manually.

| NEXIQ concept | Brother primitive | Admin surface |
|---------------|-------------------|---------------|
| Menu | `Menu` (org-scoped) | `MenuPage` / `MenuEditorPage` (`menus.tsx`) |
| Category | `MenuSection` | Sections panel (`menu-sections-editor.tsx`) — reorder via drag |
| Menu item | `Product` + section item ref | Product dialog; CSV import upserts products |
| Image | `product.media_id` | Product dialog + **Content** media library |
| Video | `product.motion_id` | Product dialog (ready/processing media) |
| Promotion | `PUT /v1/products/{id}/offer` + board elements (badge/bar) | Product dialog; canvas pieces |
| Style | `menu.style` | LookForm + presets in menu editor |
| Publish | `POST /v1/menus/{id}/publish` | Publish button + `PublishState` |
| Screens | Published layout + Go Live | **Show on screens** → `menu-screens.tsx` |
| CSV import | `POST /v1/menus/{id}/import-csv` | Import tab (`menu-csv-import.tsx`) — draft only |
| Shopify | `POST /v1/catalog/shopify/sync` | Import tab (products only) |

**Canonical path to the screen:**

```text
Menu → Section → Product → publish menu
  → published layout (NEXIQ menu widget) → device.layout_id / schedule.layout_id
  → manifest → nexiqd → Flutter MenuBoard
```

**Sold-out:** `product.sold_out`; toggled in the product list or dialog; published menus re-embed on publish / auto-republish when product changes.

**Known gaps:** Mobile app does not yet offer full menu/section/product editing (use Admin). Mr Burger custom presentation unchanged. No operator “rollback” beyond republish.

---

## What is intentionally not built yet

- **Operator content rollback** (republish-only today).
- **Playlist items that reference published menu layouts** (Option A — not chosen; Option B implemented).
- **Automatic deletion of legacy `NEXIQ · Schedule · {menu}` playlist schedules** (documented manual cleanup).
- **Attention Center**, campaigns, etc.
- **Full mobile operator parity** — see `apps/mobile/docs/OPERATOR.md` (menus, sold-out, publish, go live, fleet delivery; schedules read-only; product CRUD UI deferred).

---

## Related source files

| Area | Path |
|------|------|
| Manifest builder | `cloud/internal/manifest/manifest.go` |
| Menu API | `cloud/internal/api/content_menus.go` |
| Playlists | `cloud/internal/api/content_playlists.go` |
| Device gateway | `cloud/internal/devicegw/` |
| Protocol | `protocol/devicewire/` |
| Integration tests | `cloud/internal/api/nexiq_core_flow_test.go`, `cloud/internal/app/nexiq_core_flow_e2e_test.go` |
| Admin UX | `apps/admin/src/features/org/menus.tsx`, `menu-sections-editor.tsx`, `menu-csv-import.tsx`, `content.tsx`, `menu-screens.tsx`, … |
| Admin tests | `menu-csv.test.ts`, `menu-csv-import.test.tsx`, scheduling tests, `media-library.test.tsx` |
| Menu CSV API | `cloud/internal/api/menu_csv.go`, `cloud/internal/menus/csv/` |
| Schedule resolution | `daemon/internal/schedule/schedule.go` |

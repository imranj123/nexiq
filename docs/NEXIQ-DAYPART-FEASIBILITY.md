# NEXIQ daypart menu orchestration — feasibility study

**Task 5 (architecture only).** No schema, protocol, manifest, device, or HQ implementation in this document—only analysis and a recommended target contract.

**Source of truth:** Brother code in `brother-nexiq` (Go cloud, `protocol/devicewire`, `daemon/internal/schedule`, `daemon/internal/agent`, Flutter `player/`), plus NEXIQ Tasks 3–4 HQ findings.

---

## A. Current Brother scheduling model

| Layer | Behavior | Primary files |
|-------|----------|----------------|
| **Operator API** | `POST/PATCH/DELETE /v1/schedules` | `cloud/internal/api/content_screens.go` |
| **Persistence** | `schedules`: `playlist_id`, `days[]`, `start_time`, `end_time`, `timezone`; targets via `schedule_devices`, `schedule_groups` | `cloud/sql/queries/schedules.sql` |
| **RBAC** | `setScheduleTargets` → `targetDevices`; devices caller cannot see stay on schedule if already targeted | `content_screens.go` |
| **Manifest** | Device loads schedules via `DeviceSchedules`; each row becomes `manifest.schedules[]` with **`target.kind = playlist`** only | `cloud/internal/manifest/manifest.go` (~311–327) |
| **Default** | `device.layout_id` (published layout) or `device.playlist_id` (published playlist); layout wins over playlist for `default` | `manifest.go` (~300–309) |
| **Runtime** | `schedule.Resolve(m, now)` overrides `m.Default` when a schedule window matches | `daemon/internal/schedule/schedule.go` |
| **Player** | `nexiqd` sets `program.target` from resolve; Flutter `Program.slides()` branches on `kind` **`playlist`** or **`layout`** | `daemon/internal/agent/content.go`, `player/lib/models/program.dart` |
| **Push** | Schedule create/update/delete → `push.PushOrg` | `content_screens.go` |

**Schedule semantics (daemon, not HQ):**

- Days 0–6 (Sun–Sat), wall-clock `start`/`end` in schedule timezone (else device timezone, else UTC).
- **`end < start`:** runs overnight into next calendar day.
- **`start == end`:** whole day (`schedule.go` comments; covered in `schedule_test.go`).
- **Overlaps:** no API rejection; winner = device-scoped schedule beats group-scoped, then latest window start, then lower schedule id (`beats()` in `schedule.go`).

**Important:** `devicewire` schedule entries use the same **`target`** shape as `default` (`kind`: `playlist` | `layout` | `none`, `ref`: id) — see `protocol/devicewire/schemas/defs.schema.json` and `manifest.schema.json`. **Cloud today always sets schedule targets to playlists**, even though the wire format allows `layout`.

---

## B. Existing playlist / layout capabilities

### Playlist (API + DB)

- **`PlaylistItem`:** `asset_id`, `kind` (`image`|`video`|`layout`), **`layout` inline JSON** (title/subtitle-style map). **No `layout_id`, no `widget_id`, no `menu_id`.**
- **Types:** `cloud/internal/api/types.go` (`PlaylistItem`, lines ~257–262).
- **DB:** `playlist_items`: `asset_id`, `duration_sec`, `kind`, **`layout` jsonb** — no foreign key to `layouts` (`cloud/sql/queries/playlists.sql`).
- **Publish:** `publishPlaylist` copies working items into a **frozen JSON snapshot** (`content_playlists.go`); screens play the snapshot, not the draft.

### Manifest playlist embedding

For each published playlist item (`manifest.go` ~247–270):

- If `asset_id` → manifest item with asset kind/url.
- Else → `kind = layout`, **`Slide = inline snapshot only`** (from published playlist JSON). **No lookup of `manifest.layouts` by id.**

### Layout + menu board (default path)

- **Layout zones** reference `widget_id` / `media_id` / nested `playlist_id` in **published layout snapshot**.
- **Menu widget** (`type: menu`, `config.menu_id`) is live in DB; at manifest build, **`config.menu` is filled from the menu’s published JSON blob** when `status == published` (`manifest.go` ~165–211).
- **Unpublished menu edits** do not change the published blob → **draft does not appear on devices** until `POST /v1/menus/{id}/publish`.

### Player rendering (traced)

| Path | Code | Full menu board? |
|------|------|------------------|
| **`program.kind == layout`** | `program.dart` ~117–130 → `_expandLayout` → `LayoutSlide` → `MenuBoard` for `widget.type == menu` | **Yes** |
| **`program.kind == playlist`** | `program.dart` ~80–116 → items use **`raw['slide']` inline only** | **No** (title/subtitle/image unless inline zones manually built) |
| **Playlist item with `layout.zones`** | `playlist_slide.dart` → `LayoutSlide` if zones non-empty | **Possible in theory** if snapshot contained full zones+widget+menu JSON; **not produced by cloud today** |

### Question 1 — direct answers (code-traced)

| # | Question | Answer |
|---|----------|--------|
| 1 | Playlist item reference a **layout** id? | **No** (API/DB/manifest). |
| 2 | Reference a **menu widget**? | **No**. |
| 3 | Represent a **complete menu board**? | **Not via reference.** Only via default **`layout` target** or inline snapshot hack. |
| 4 | Multiple layouts in one playlist? | **Multiple items**, each inline `layout` or media — not layout refs. |
| 5 | Manifest layout refs **inside** playlists? | **No** — only inline `slide`. |
| 6 | Flutter render layout refs from playlist items? | **No** for ref ids; **yes** for inline zones in `item.layout`. |
| 7 | nexiqd switch correctly? | **Yes** between default and schedule targets; **yes** for `layout` or `playlist` at program level. |
| 8 | Schedule activate playlist? | **Yes today.** Could activate **layout** if cloud emitted `target.kind=layout` (player already supports). |

---

## C. Option A — Schedule → published playlist → playlist item → published menu layout

**Concept:** One playlist item points at a published menu layout (fullscreen menu widget zone).

### Required changes (if pursued)

| Area | Change |
|------|--------|
| **Database** | Add e.g. `layout_id` (nullable) on `playlist_items`, or store ref inside `layout` json with validation. |
| **API** | Extend `PlaylistItem`; publish rules: referenced layout must be **published**. |
| **Manifest** | When building playlist items, resolve `layout_id` → include layout in `manifest.layouts` and set item to play as **layout** (new manifest item shape or `kind`+`ref`). |
| **Protocol** | Extend `PlaylistItem` in `devicewire` (today: `asset`, `slide`, `kind` — no layout ref). **Smallest extension:** optional `layout_ref` on playlist item + builder fills layouts map (already ships full layouts for device default). |
| **Flutter** | **`program.dart` `slides()`** for playlist items: if item has layout ref, build slide like `kind==layout` branch (reuse `_expandLayout`). **`playlist_slide.dart`** unchanged if program layer expands. |
| **nexiqd** | Likely **none** if program JSON carries enough layout/widget data (already passes full `layouts`/`widgets` maps). |
| **ETag / publish** | Playlist publish must snapshot **reference + resolved published layout version** or re-resolve at manifest build from live published layout (prefer manifest-time resolve from **published** layout + **published** menu embed — same as default path). |

### Pros / cons

- **Pros:** Keeps schedule→playlist operator model; one schedule row per daypart still maps to one playlist.
- **Cons:** **Three-hop** (schedule→playlist→layout); player + manifest + API surface area; playlist publish semantics get harder; duplicates what **layout target** already does at schedule level.

**Verdict:** Feasible with **protocol + manifest + player + DB** work. **Less pure than Option B** because schedules already support `layout` targets on the wire.

---

## D. Option B — Schedule → `layout_id` → published menu layout

**Status: implemented (Task 6).** Migration `00028_schedule_layout_target.sql`; API + manifest + NEXIQ HQ layout schedules.

**Concept:** Schedule row targets a **published layout** (menu widget zone) instead of (or in addition to) a playlist.

### Current gap

- DB: `schedules.playlist_id` **required** today (`InsertSchedule`).
- Manifest: schedule **`Target` forced to `TargetPlaylist`** (`manifest.go` ~324–326).
- **Protocol + player + daemon:** already support **`target.kind = layout`** on schedules (`defs.schema.json`, `Program.slides()` layout branch, `schedule.Resolve` passes target through).

### Required changes (evaluation only)

| Area | Change |
|------|--------|
| **Database** | Add **`layout_id`** (nullable FK) on `schedules`; constraint: exactly one of `playlist_id`, `layout_id` (or explicit `target_kind`). Migration + backfill existing rows (playlist only). |
| **API** | `ScheduleCreate` / `SchedulePatch`: optional `layout_id`; validation: layout **published**, org-scoped, RBAC on targets unchanged. |
| **Manifest** | For each schedule, if `layout_id` set and layout published → `Target{Kind: layout, Ref: id}`; include layout/widgets/menus in manifest same as default path. |
| **Protocol** | **No schema change** if schedule `target` already allows `layout` (it does). |
| **nexiqd** | **No change** (already resolves layout targets). |
| **Flutter** | **No change** for schedule→layout (uses existing layout program path + `MenuBoard`). |
| **Migration** | One migration; existing schedules remain playlist-based. |
| **Backwards compatibility** | Old devices: already understand layout targets; old cloud: only emits playlist schedules until upgraded. |

### Pros / cons

- **Pros:** **Shortest path** to full menu boards in dayparts; reuses **existing menu embed + publish safety**; no playlist-item protocol invention; operator mental model maps to “this menu’s layout during this window.”
- **Cons:** Schedule model carries two content types (playlist vs layout); HQ must still hide layout ids behind “Lunch Menu 11:00–15:00.”

**Verdict:** **Best architecture purity** for “full menu in a time window” with **minimal player/protocol churn**.

---

## E. Option C — HQ-only orchestration (no core model change)

**Concept:** Auto-create widget, layout, playlist, schedule (Task 4 pattern) per menu/daypart.

### What HQ can do today without cloud changes

- **Default menu:** `device.layout_id` → full menu board (**works**).
- **Scheduled window:** schedule → **published playlist** with inline `layout` slide (Task 4) → **not** a full menu board; only title-style slide unless HQ embeds a **full frozen JSON tree** in `playlist_items.layout` at publish time.

### Frozen snapshot playlist (HQ-only hack)

HQ could publish a playlist whose item `layout` JSON contains **zones + widget + embedded `config.menu` snapshot** copied at publish time.

| Criterion | Assessment |
|-----------|------------|
| **Clean** | **No** — duplicates menu JSON outside `menus.published`. |
| **Maintainable** | **Weak** — menu publish must **re-publish every affected schedule playlist** or screens stay on old snapshot. |
| **Idempotent** | Hard — naming (`NEXIQ · Schedule · {menu}`) helps; overlapping edits need careful If-Match chains. |
| **Version safety** | **Can** preserve v5 if playlist published snapshot copied v5 JSON and menu v6 stays draft — but **decoupled** from menu publish unless HQ hooks republish. |
| **Scalable** | Poor for many dayparts/screens (object proliferation). |

**Verdict:** Acceptable for **prototypes** only. **Not** a long-term architecture for DEFAULT + multiple full-menu dayparts.

---

## F. Published version safety

Brother menu safety model (verified in `content_menus.go` + `manifest.go`):

- **Draft edits** bump working `version` and set `has_unpublished_changes`; **`menus.published` JSON unchanged** until publish.
- **Manifest embed** uses **`published` blob only** when building widget `config.menu`.
- **Layouts** use **published layout snapshot** for zone structure; widget bodies resolved at manifest build from **live widget row** + **published menu** content.

| Approach | Menu v5 on screen while v6 draft? |
|----------|-----------------------------------|
| **Default `layout_id`** | **Yes**, until menu republish + manifest refresh. |
| **Option B schedule → layout** | **Yes**, same embed path when that layout is active. |
| **Option A playlist → layout ref** | **Yes**, if manifest resolves from published layout/menu at build time (not draft). |
| **Option C inline snapshot in playlist** | **Yes**, if playlist snapshot frozen at v5 and never republished; **risk** if operator republishes menu but HQ fails to republish playlist. |

**Reject:** Any approach that points scheduled content at **draft** menu or **unpublished** layout/playlist (already omitted from manifest).

---

## G. Multi-menu / daypart scenarios

**Target scenario (Screen 1):**

| Window | Content |
|--------|---------|
| Default | Closed menu |
| 11:00–15:00 | Lunch menu |
| 15:00–18:00 | Snack menu |
| 18:00–22:00 | Dinner menu |
| 22:00–11:00 | Default (closed) |

**Representation with Option B (recommended):**

- `device.layout_id` = **Closed** menu layout (published).
- Three **schedules**, each `layout_id` = that menu’s published layout, device-scoped to Screen 1, non-overlapping times (Asia/Colombo or venue TZ).
- **22:00–11:00:** no matching schedule → **`schedule.Resolve` returns default** (closed layout).

**Brother overlap semantics apply** if HQ misconfigures overlapping windows (warning only in HQ; no new conflict algorithm).

| Scenario | Supported? |
|----------|------------|
| Same menu twice (two windows) | **Yes** — two schedule rows, same `layout_id`, different times. |
| Same menu, many screens | **Yes** — `device_ids` on each schedule (or groups). |
| Different schedules per screen | **Yes** — per-schedule device targeting. |
| Workspace scope | **Yes** — existing device list + RBAC. |
| Overnight snack 22:00–02:00 | **Yes** — `end < start` in daemon. |

**Option C** could approximate with multiple playlist schedules but **not** full menus without snapshot hacks.

---

## H. Multi-screen / group scenarios

**Example:** Lunch 11:00–15:00 on TV 1–3; Dinner 15:00–22:00 on TV 1–2 only.

- **Schedule “Lunch”:** `device_ids: [tv1, tv2, tv3]`, `layout_id` = lunch layout.
- **Schedule “Dinner”:** `device_ids: [tv1, tv2]`, `layout_id` = dinner layout.
- **TV 3 after 15:00:** no dinner schedule → **default** (e.g. closed layout on `device.layout_id`).

**Groups:** `group_ids` work the same (`TestSchedulesReachScreensThroughGroups`); device-direct scope beats group when both match.

No new targeting model required.

---

## I. Player impact

| Change | Files | Minimum? |
|--------|-------|----------|
| **Option B (schedule → layout)** | **None** for menu playback | **Yes** — `program.dart` layout path + `layout_slide.dart` + `menu_board.dart` already handle menu widgets. |
| **Option A (playlist → layout ref)** | `player/lib/models/program.dart` (playlist branch); possibly `playlist_slide.dart` | Required |
| **Option C snapshot** | None if snapshot matches `LayoutSlide` zone shape | Fragile data contract |

**Mr Burger / templates:** Menu rendering goes through **`MenuBoard`** with manifest menu JSON — **no separate Mr Burger path** in Flutter player for Brother menus. Future template work should keep feeding **`config.menu`** snapshot, not a second renderer.

---

## J. Manifest impact

### Ideal shape (conceptual, Option B)

```json
{
  "default": { "kind": "layout", "ref": "lay_closed" },
  "schedules": [
    {
      "id": "sch_lunch",
      "days": [1,2,3,4,5,6,0],
      "start": "11:00",
      "end": "15:00",
      "timezone": "Asia/Colombo",
      "target": { "kind": "layout", "ref": "lay_lunch" },
      "scope": "device"
    },
    {
      "id": "sch_dinner",
      "start": "15:00",
      "end": "22:00",
      "target": { "kind": "layout", "ref": "lay_dinner" },
      "scope": "device"
    }
  ],
  "layouts": { "...": "published zones + menu widget" },
  "widgets": { "...": "config.menu = published snapshot" },
  "playlists": { }
}
```

**Current schema:** `schedules[].target` already allows **`layout`** (`manifest.schema.json`). **Gap is cloud emission + DB**, not wire format.

**Smallest extension if avoiding schedule DB change:** none recommended — playlist indirection cannot reference layouts without broader changes (Option A).

---

## K. Database impact

| Option | DB change |
|--------|-----------|
| **A** | `playlist_items.layout_id` (+ FK) or equivalent |
| **B** | `schedules.layout_id` (+ CHECK one target type) |
| **C** | **None** (more rows: widgets, layouts, playlists, schedules) |

---

## L. Migration impact

| Option | Migration risk |
|--------|----------------|
| **A** | Medium — playlist items backfill null |
| **B** | **Low** — add nullable column; existing schedules keep `playlist_id` only |
| **C** | None — operational debt instead |

---

## M. Recommended architecture

**Primary recommendation: Option B — schedule targets published menu layout (`layout_id`).**

**Reason (from code, not generics):**

1. **`devicewire` already allows schedule `target.kind = layout`.**
2. **`schedule.Resolve` + `Program.slides()` already play layout targets with `MenuBoard`.**
3. **Menu version safety reuses manifest menu embed** (published blob only) — same as default path.
4. **Avoids inventing playlist-item layout references** (Option A) and **avoiding snapshot soup** (Option C).
5. **Task 4 limitation** (schedule→playlist cannot show full menu) is fixed at the **correct layer** (schedule target), not by bigger playlists.

**Secondary:** Keep **playlist schedules** for non-menu loops (media, title slides, campaigns later).

**HQ (NEXIQ) stays responsible for** hiding widgets/layouts/schedule ids — see §N.

---

## N. Target NEXIQ contract (operator + internal)

### Operator experience

```text
Menu → Select screen(s) → Select time window(s) → Go live
```

For one menu action:

- **“All the time (default)”** → set screen default to this menu.
- **“Add time slot”** → add/update a **daypart** for this menu on selected screens.

For venue setup, aggregate:

```text
DEFAULT MENU: Closed
DAYPARTS:
  Lunch Menu   11:00–15:00   screens {TV1, TV2, TV3}
  Snack Menu   15:00–18:00   screens {TV1, TV2, TV3}
  Dinner Menu  18:00–22:00   screens {TV1, TV2}
```

### Internal data relationship (recommended)

| NEXIQ concept | Brother primitives |
|---------------|-------------------|
| **Menu** | `menus` + publish |
| **Menu board layout** | Reusable **`NEXIQ · {menu name}` layout** + menu widget (`menu_id`) — publish layout |
| **Default on screen** | `devices.layout_id` → closed (or chosen default) layout |
| **Daypart “show menu M on screens S at T”** | **`schedules` row:** `layout_id` → M’s layout, `device_ids`, days, start, end, timezone |
| **Delivery** | Manifest default + schedules → `schedule.Resolve` → player |

**Idempotency keys (HQ service, next task):**

- One layout per menu name pattern (reuse Task 3 `findMenuLayout`).
- One schedule per **(menu id, start, end, timezone)** or stable operator id — PATCH with If-Match, don’t duplicate rows on every click.

**On menu publish:** bump manifest via existing push; **do not** auto-change draft; scheduled content keeps last **published** menu JSON until next publish (existing Brother behavior).

---

## O. Test plan (for implementation task — not run here)

1. **Default menu** — `device.layout_id`, manifest default layout, player `MenuBoard`.
2. **Lunch daypart** — schedule → lunch layout, active window overrides default.
3. **Dinner daypart** — second schedule, non-overlapping.
4. **Multiple dayparts + default fallback** — gaps show closed default.
5. **Published v5 stable** — edit menu draft v6; manifest still embeds v5 until publish.
6. **Publish v6** — after menu publish + manifest, active window shows v6.
7. **Multiple screens** — schedule `device_ids` subset.
8. **Screen groups** — `group_ids` path unchanged.
9. **Workspace scope** — unauthorized device rejected server-side.
10. **Overnight** — `22:00–02:00` schedule active across midnight.
11. **Overlapping schedules** — daemon `beats()` picks documented winner.
12. **Offline device** — config accepted; delivery pending (HQ truthful status).
13. **Manifest generation** — schedule target `layout`; layouts/widgets/menus populated.
14. **Device application** — `manifest_applied` / version match.
15. **Player rendering** — scheduled window shows full menu sections/prices (`menu_board_test.dart` pattern + integration).

**Existing tests to extend:** `TestSchedulesReachScreensThroughGroups`, `TestNEXIQCoreMenuToScreenManifest`, `daemon/internal/schedule/schedule_test.go`, `menu-go-live.test.ts` (HQ).

---

## P. Exact implementation steps (next task — do not start in Task 5)

1. **Cloud DB migration:** `schedules.layout_id` nullable; CHECK `(playlist_id IS NOT NULL) <> (layout_id IS NOT NULL)` (or equivalent).
2. **API types + handlers:** accept `layout_id`; validate published layout; `in_use` rules if layout deleted.
3. **`manifest.go`:** emit schedule `TargetLayout` when `layout_id` set; continue playlist path otherwise; ensure layout ids collected for `PublishedLayoutsByIDs` + widget/menu embed.
4. **OpenAPI + admin client regen.**
5. **HQ service:** `upsertDaypart({ menuId, screens, days, start, end, tz })` → ensure published menu layout + create/update schedule with `layout_id` (not playlist) for full-menu dayparts.
6. **HQ UI:** daypart list on screen or menu; default vs dayparts; overlap warnings (existing client helper pattern).
7. **Tests:** Go API manifest test for schedule→layout menu embed; daemon resolve test with layout target; HQ unit tests for idempotent upsert.
8. **Docs:** Update `NEXIQ-CORE-FLOW.md` when implemented.

**Explicitly defer:** Option A playlist layout refs unless product requires playlist-based dayparts for non-menu content in the same schedule row.

---

## Contradictions / notes discovered

| Topic | Note |
|-------|------|
| **Protocol vs cloud** | Schedule **`target.layout` is valid on wire** but **cloud never emits it** today — Task 4 doc is correct. |
| **Task 4 scheduled mode** | Playlist + inline slide **cannot** satisfy full-menu dayparts; aligns with this study. |
| **Widgets live vs snapshots** | Menu content on devices comes from **published menu JSON at manifest build**, not from draft rows — critical for §F. |
| **CURRENT digi-menu** | Uses display-scoped schedule slots + revisions — **different model**; not applicable to Brother merge. |

---

## Task 5 deliverable summary

| Item | Result |
|------|--------|
| **Files changed** | `docs/NEXIQ-DAYPART-FEASIBILITY.md` (this file) only |
| **Tests run** | None (architecture-only task) |
| **Recommendation** | **Option B:** `schedules.layout_id` → published menu layout; manifest schedule target `layout`; HQ orchestrates dayparts without exposing primitives |
| **Why** | Player, daemon, and wire format **already support layout schedule targets**; menu publish safety **already matches** NEXIQ requirements; Options A/C add complexity without benefit |

---

## Implementation status (Tasks 6 + scheduling batch)

| Item | Status |
|------|--------|
| **Option B (cloud)** | Implemented — migration `00028`, API, manifest `target.kind=layout` |
| **HQ multi-daypart** | `NEXIQ · {menu} · {daypart}` layout schedules; `device.layout_id` default; stale managed schedule deletion on Go Live |
| **Overlap** | HQ rejects overlapping dayparts in one plan; daemon `Resolve` semantics unchanged |
| **Legacy `NEXIQ · Schedule · {menu}` playlist** | Not auto-deleted; optional manual cleanup in Brother Schedule UI |
| **Daemon conflicts** | Unchanged: device-scoped beats group-scoped; then latest window start; then lower schedule id. NEXIQ layout dayparts participate like any other schedule; gaps fall back to `manifest.default` (menu layout on device) |
| **Tests (HQ)** | `menu-go-live.test.ts`, `menu-nexiq-schedules.test.ts`, `menu-schedule-validation.test.ts` — run via Admin Vitest |
| **Tests (cloud/daemon)** | `schedule_layout_test.go`, `TestResolveLayoutSchedule`, `TestResolveMultipleLayoutDayparts` — require Go + Postgres (`task test:cloud`, `task test:daemon`) |

**Option B:** **Implemented** (see `NEXIQ-CORE-FLOW.md` § NEXIQ operator flow).

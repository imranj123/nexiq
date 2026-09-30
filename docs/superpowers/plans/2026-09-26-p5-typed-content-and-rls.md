# P5 — Typed content, row-level security, conflicts, approvals

## Context

All org content lives in one JSONB table: `records(org_id, kind, id, body)`, with 11 kinds (playlist, media,
folder, layout, widget, approval, wall, group, schedule, activity, mesh_server).

- **How content is handled today.** `internal/api/catalog*.go` merges untyped maps. Cross-references are
  checked by hand (`checkReferences`), and nothing stops a stale reference later.
- **Isolation.** Tenant isolation depends on every query remembering `WHERE org_id = $1`.
- **Concurrent edits.** Two people editing a playlist silently overwrite each other.
- **Editors reach screens.** Saving content goes live on screens through layouts
  (`Pusher.PushLayoutsUsing`), so approvals don't gate what plays.
- **Workspace scopes** are stored but not enforced (deferred from P3).

P5 gives each kind a real table:
- Composite FKs make cross-tenant or dangling references impossible.
- Row-level security (FORCE) covers every org table, as defense in depth against a missing filter.
- Optimistic concurrency (ETag / If-Match).
- Idempotent creates.
- A publish/approval state machine, so screens show only published snapshots.
- Plan and per-org feature flags; Walls and Mesh stay off.
- Workspace-scope enforcement.

Both clients update in the same phase.

## Findings that shape the plan

- **Postgres roles.** The sandbox `nexiq` login is not a superuser and can't create roles. Everywhere else
  (compose, CI services, the kind smoke DB), `POSTGRES_USER=nexiq` *is* a superuser, and superusers bypass
  RLS. Decisions:
  - **No extra Postgres roles.** RLS keys on settings instead:
    - Tenant work runs in a transaction with `set_config('app.org_id', $org, true)`.
    - The platform pool connects with the startup parameter `app.scope=platform`; tested: custom settings
      work in the startup packet.
    - Policies: `USING/WITH CHECK (org_id = current_setting('app.org_id', true) OR current_setting('app.scope', true) = 'platform')`.
    - Unset means zero rows (fail closed).
    - This needs no CREATEROLE on managed Postgres. It guards against logic bugs, not SQL injection, which
      parameterized queries prevent (documented).
  - **Tables are owned by the login role.** So every org table gets `FORCE ROW LEVEL SECURITY`, and data
    migrations `set_config('app.scope','platform', true)` first.
  - **The runtime refuses to start as a superuser or a BYPASSRLS role** outside development (warns in
    development). testdb refuses too.
  - **Compose, CI and kind switch to a non-superuser `nexiq`:**
    - Compose and kind: `POSTGRES_USER=postgres` plus an init script that creates `nexiq LOGIN CREATEDB`
      owning the database.
    - CI: one psql step after the service starts.
- **Tables with `org_id` that get RLS:**
  - Existing: workspaces, devices, memberships, invites, sessions, login_challenges, handoff_codes,
    support_sessions, slug_history, audit_log, fleet_snapshots.
  - Plus all the new content tables.
  - Identity, gateway, inventory, platform, jobs and sign-in code keep the platform pool.
- **`AssignDevice` bug:** it moves a unit to another org without clearing its playlist, layout or group.
  Composite FKs would reject that. Fix: clear them, like `ReturnToInventory`.
- **Org purge:** `DELETE organizations` sets `devices.org_id` to NULL but leaves the content references.
  The purge must return the org's devices to inventory first.
- **Tooling:**
  - sqlc v1.31.1 installs fine (`go install`, cgo).
  - Huma v2.39.1 ships a `conditional` package for If-Match.
  - Mobile calls playlists, media, folders, layouts, widgets, approvals, devices and reports. It has no
    walls or mesh screens.
- **Expand/contract:** `records` is dropped in this phase. That is acceptable only because no environment
  runs an N-1 release yet (no deploy target exists). This is recorded as the last exception.

## Decisions (defaults I'll take unless you say otherwise)

- **Deleting content that is in use is refused**, with 409 `in_use` and a detail such as "Screens are showing
  it" or "It is in a playlist". Exceptions:
  - Deleting a folder moves its media to the top level (as today).
  - Deleting a device drops it from groups, schedules and walls.
- **Screens show only published snapshots.**
  - Playlists and layouts keep a working copy plus `published` (the JSON the device gets) and
    `published_version`.
  - Editors save drafts. Publishing (publisher and up), or approving an approval, copies the working copy to
    the snapshot.
  - `has_unpublished_changes` is exposed.
  - Widgets and media stay live: they are components, and this is documented.
  - Migrated published playlists and all migrated layouts start published, so screens don't change.
- **Approvals bind to a version.**
  - Approving fails with 409 `changed_since_request` if the resource changed after the request.
  - Only one pending approval per resource (409 `already_pending`).
  - Self-approval is checked by user id.
- **Conflicts:** `If-Match` mismatch → **412** `version_conflict` (HTTP semantics; the master plan said 409).
  Every resource carries `version`; GET sends `ETag`.
- **Groups have one source of truth:** `devices.group_id`. `Group.device_ids` is derived from it and
  setting it moves screens. A screen is in at most one group, as the screen picker already assumes.
- **Activity is served from `audit_log`.** Content writes now write audit entries; the empty `activity`
  kind goes away.
- **Feature flags:** `organizations.features text[]` holds per-org overrides on top of plan defaults.
  - `walls` and `mesh` are off for every plan.
  - Platform admins can enable them per org (for pilots).
  - A disabled feature gives 403 `feature_disabled`.

## Tasks (one commit each, pushed after each; every task keeps CI green)

**1. Database roles and RLS plumbing.**
- **Store:**
  - `store.Store` gains a `tenant` pool beside today's platform pool; `store.Open` opens both.
  - `db.Options.Platform` sets the `app.scope=platform` startup parameter.
  - `s.inOrg(ctx, orgID, fn)` runs `fn` in a transaction on the tenant pool after
    `set_config('app.org_id', …, true)`. Inside an existing `InTx` it sets the setting locally and joins.
  - Org-scoped methods move onto `inOrg`: device list/page/get/update/unassign/showing/exist, workspace
    CRUD, members, invites and fleet history by org, and the org audit page. Everything else stays on
    the platform pool.
- **Startup check** (`internal/db`): refuse superuser or BYPASSRLS outside development.
- **testdb:**
  - `testdb.Store(t)` returns a two-pool store.
  - The fixture pool (`testdb.New`) is a platform pool.
  - Refuses a superuser URL.
- **Migration `00010_row_level_security.sql`:**
  - RLS + FORCE + a `tenant_isolation` policy on the 11 existing org tables.
  - `devices.workspace_id` becomes a composite FK: `UNIQUE (org_id, id)` on workspaces and devices;
    `ON DELETE SET NULL (workspace_id)`.
  - CHECK: a device without an org holds no workspace, playlist, layout or group.
- **Fixes:** `AssignDevice` clears content refs; `PurgeDeletedOrgs` returns devices to inventory first.
- **Infra:**
  - Compose: postgres superuser plus `deploy/compose/postgres-init.sql`, which creates the non-superuser
    `nexiq`.
  - CI cloud, image and e2e jobs: a step that creates the `nexiq` role.
  - `deploy/charts/nexiq/ci/postgres.yaml`: same init, through a ConfigMap.
  - README note: `task dev:reset` for old volumes.
- **Tests:**
  - A schema lint in `internal/db` (every table with `org_id` has RLS enabled and forced plus the policy;
    every FK between two org tables includes `org_id`).
  - A "no org ⇒ 0 rows / cross-org insert rejected" test, looping over every org table.

**2. Typed content schema, sqlc, data migration** (`00011_typed_content.sql`, `00012_drop_records.sql`).
- **Tables**, each with PK `(org_id, id)`, `version bigint`, timestamps, and RLS + FORCE + policy:
  - `folders`
  - `media_assets`: `folder_id` → folders, `ON DELETE SET NULL (folder_id)`.
  - `playlists`: `status`, `published jsonb`, `published_version`, `published_at`.
  - `playlist_items`: position, item id, `asset_id` → media (no action), `duration_sec`, `kind`, `layout jsonb`.
  - `layouts`: `template`, `is_template`, and the same published columns.
  - `layout_zones`: geometry plus `playlist_id`, `media_id`, `widget_id` FKs.
  - `widgets`
  - `schedules` (`playlist_id` FK, `days smallint[]`, `start_time`/`end_time` text, `timezone`) plus
    `schedule_devices` and `schedule_groups`, which cascade.
  - `device_groups`
  - `approvals`: `playlist_id` or `layout_id` (CHECK exactly one; cascade), `resource_version`,
    `requester_id`/`requester`, `reviewer`, notes, `decided_at`; a partial unique index on the pending one.
  - `walls` plus `wall_panels` (`device_id` FK, `SET NULL (device_id)`).
  - `mesh_servers`
- **Device references:** `devices.playlist_id`, `layout_id` and `group_id` get composite FKs.
- **Data migration** runs as SQL in `00011`, under `app.scope=platform`:
  - Every kind is copied from `records` with defensive casts (`pg_temp` try-timestamp; enums fall back to
    defaults).
  - Dangling references are dropped or nulled.
  - `group.device_ids` → `devices.group_id`.
  - Published playlists and all layouts get their snapshot.
  - Stale device references are nulled.
- **`00012_drop_records.sql`** drops `records` and its index.
- **sqlc:**
  - `cloud/sqlc.yaml` reads the migrations dir; queries live in `cloud/sql/queries/*.sql`; output goes to
    `internal/store/contentdb` (pgx/v5).
  - `task gen:sqlc`; a CI drift check (`sqlc generate && git diff --exit-code`) in the cloud job.
- **Test:** a migration fixture seeds `records` on a database migrated to 00009, including malformed and
  cross-tenant documents, then migrates up and asserts the typed rows.

**3. Content API on typed storage.** Replaces `catalog.go`, `catalog_ops.go`, `catalog_rules.go` and the
`records` paths in `push.go`.
- **Structure:** per-kind handlers in `internal/api/content_*.go` over `store.Content(ctx, orgID, fn(*contentdb.Queries))`.
  - FK violations (23503) map to `in_use` or `invalid_reference` by constraint name.
  - Keep: `serverOwned` semantics (the typed inputs simply lack those fields), the `fillNil` contract, and
    the layout-template seeding (`ensureLayoutTemplates`).
- **Versioning:** `version` on every resource.
  - GET sets `ETag: "<version>"`.
  - PATCH and DELETE take an optional `If-Match` (412 `version_conflict` on mismatch).
  - `UPDATE … WHERE version = $n`.
- **Publish state machine:**
  - `publish-playlist` and the new `publish-layout` (publisher) copy the working copy into the snapshot.
  - `has_unpublished_changes` is exposed.
  - Approvals: create records `resource_version`, one pending per resource; approve publishes that version
    or answers 409; reject/approve only from pending; no self-approval (by user id).
- **Pusher:** reads published snapshots via sqlc.
  - A layout zone's playlist uses the playlist's snapshot.
  - Widgets and media stay live.
  - `PushLayoutsUsing` becomes one SQL query over `layout_zones`.
- **Activity:** `/v1/activity` reads the org's content audit entries. Content writes call `auditIn`
  (`playlist.published`, `approval.approved`, …).
- **Idempotency-Key** on POST: an HTTP middleware (`internal/api/idempotency.go`).
  - Table `idempotency_keys(principal, key, method, path, request_hash, status, headers, body, created_at)`.
  - The principal is a hash of the session credential.
  - Replays a stored response under 500; a key reused with a different request → 422
    `idempotency_key_reused`; one still in flight → 409.
  - 24 h retention, purged by maintenance.
  - Documented as a header parameter on POST operations.
- **Feature flags** (`internal/features`): plan defaults plus `organizations.features`.
  - `authz.Rule` gains `Feature`; walls and mesh operations require their flag.
  - `Me.features`; the platform org PATCH takes `features`.
- **Workspace scope:** `authn.Caller` carries the membership's `workspace_ids`.
  - Devices list, get, patch, command, delete and claim are limited to them (404 outside; claim needs a
    workspace in scope).
  - Device references in groups, schedules and walls are checked against the visible devices.
  - Fleet and uptime reports are scoped.
- **Spec, types and tests:**
  - Regenerate the spec and both TS clients; authz golden file and matrix.
  - New tests: conflict, idempotency replay/reuse, publish/approval transitions, in-use deletes, feature
    gating, workspace scope, and Pusher snapshots.

**4. Clients.**
- **Admin:**
  - PATCH sends `If-Match` from the loaded `version`. A shared `useWrite` 412 handler shows a "Changed by
    someone else" dialog: reload, or keep editing.
  - The playlist and layout editors show "Unpublished changes", with Publish (publisher) or Ask for
    approval (editor); the layout editor gains these.
  - `in_use` errors show inline.
  - Labs nav and command items are hidden unless `me.features` includes them.
  - Platform org detail gets a "Labs features" card with switches.
  - Approvals show version-conflict errors.
  - MSW fixtures, unit tests and e2e (conflict dialog, publish flow, feature toggle) are updated.
- **Mobile:**
  - The regenerated schema compiles.
  - PATCH sends `If-Match` where a `version` is at hand; a 412 shows a snackbar and reloads.
  - POSTs carry an `Idempotency-Key` and retry once on a network error with the same key.
  - Jest tests for both.

**5. Docs and wrap-up.**
- ADR 0011 (RLS by settings, not roles).
- `docs/superpowers/plans/2026-09-26-p5-typed-content-and-rls.md` with status notes.
- READMEs: database roles, `task gen:sqlc`, conflicts and idempotency for API clients.
- Full `scratchpad/verify/run.sh` and e2e, then push and update the resume point.

## Critical files

- `cloud/internal/db/migrations/00010_row_level_security.sql`, `00011_typed_content.sql`,
  `00012_drop_records.sql`, and `internal/db/db.go` (options, startup check)
- `cloud/sqlc.yaml`, `cloud/sql/queries/*.sql`, `cloud/internal/store/contentdb/` (generated)
- `cloud/internal/store/{types.go,db.go,device*.go,org.go,content.go}`, `internal/testdb/testdb.go`
- `cloud/internal/api/content_*.go` (new), `push.go`, `devices.go`, `reports.go`, `platform.go`,
  `idempotency.go` (new), `types.go`
- `cloud/internal/authz/authz.go`, `internal/authn`, `internal/features/` (new), `internal/app/assemble.go`,
  `internal/jobs/jobs.go`
- `compose.yaml`, `deploy/compose/postgres-init.sql`, `deploy/charts/nexiq/ci/postgres.yaml`,
  `.github/workflows/ci.yml`, `Taskfile.yml`
- `apps/admin/src/{api/client.ts,features/org/*,features/platform/org-detail.tsx,entries/org/routes.tsx}`
- `apps/mobile/src/lib/api/index.ts`

## Reuse

- `auditIn` (`internal/api/audit.go`), for content audit entries.
- `store.Cursor` and `pageOf`, for paging typed lists.
- `unfile`, `recordDecision` and `fillNil` behaviour, re-expressed on typed rows.
- The existing report helpers.
- `Pusher.send`/`PushShowing`.
- testdb template databases.
- The admin `useWrite` and `ConfirmDialog`.
- The mobile snackbar/banner error pattern.

## Verification

- **Cloud:**
  - `go test -race ./...` against local PG16, running as the non-superuser `nexiq`. Covers:
    - the RLS and schema lint;
    - the records migration fixture;
    - the authz matrix and golden file;
    - conflict, idempotency, approvals, in-use and scope tests.
  - `golangci-lint`, `sqlc generate` + `git diff --exit-code`, the spec drift test.
- **Clients:** regenerate the TS clients, then:
  - admin lint, typecheck, vitest, build and `check-bundles`;
  - mobile lint, typecheck and jest;
  - Playwright e2e against the embedded build, plus new specs for the conflict dialog, publish and
    approval flow, and a platform feature toggle.
- **Manual:** Chromium screenshots of the playlist and layout editors (unpublished changes, conflict dialog).
- **Full:** `scratchpad/verify/run.sh` (start `dockerd` first). Commit per task and push to
  `claude/gifted-babbage-e1pvi0`.

**Tooling notes:**
- Use `/root/go/bin/golangci-lint` and `/root/go/bin/sqlc`.
- Export `NEXIQ_TEST_DATABASE_URL=postgres://nexiq:nexiq@localhost:5432/nexiq?sslmode=disable`.
- Start `dockerd` for the promtool check in `chart-check`.
- Browser e2e: `cd apps/admin && npm run e2e`, with Mailpit from `scratchpad/mailpit` and the
  `nexiq_e2e` database (the run wipes it).

## Status

- [x] **1. RLS plumbing** — see the commit for P5.1.
- [x] **2. Typed content schema and sqlc.** Changed from the plan: this task adds the empty tables
  (`00011_typed_content.sql`) and the sqlc queries. The copy out of `records`, the device FKs to
  playlists, layouts and groups, and the drop all move to task 3, with the API switch. That way no
  release writes to `records` after its rows are copied.
  - A `devices_leave_org` trigger takes a screen out of its organization's schedules and walls, whatever
    moves it.
  - sqlc emits a params struct for every query, so org and id strings can't be swapped.
  - CI runs `sqlc diff` and `sqlc vet`.
- [x] **3. Content API on typed storage.**
  - [x] **3a:**
    - Records move out via `00012` (fixture-tested) and `records` is dropped.
    - Typed handlers (`internal/api/content_*.go`) replace `catalog*.go`.
    - Versions/ETag and If-Match: 412 `version_conflict`.
    - Published snapshots: playlists inline media URLs and whole-second durations for nexiqd; new
      `publish-layout`. The Pusher sends only published content.
    - Approvals bound to a version (`already_pending`, `changed_since_request`). Editors may withdraw
      their own requests (`reject-approval` is now editor, and the handler checks it is their own).
    - `in_use` deletes, including content only a published snapshot shows.
    - Groups via `devices.group_id`.
    - Activity from `audit_log`: content writes are audited.
  - [x] **3b: Idempotency-Key.** Middleware around the API, table `idempotency_keys` (00013).
    - The principal is a hash of the session credential.
    - Replays answers below 500 (`Idempotent-Replayed: true`): 422 when the key is reused for another
      request, 409 while the first request is still running.
    - Anonymous requests pass straight through.
    - Documented on every authenticated POST; purged by maintenance after 24 h.
  - [x] **3c: Feature flags.**
    - `internal/features`: each plan's features, plus `organizations.features` (00014) turned on per org.
    - `walls` and `mesh` are off on every plan.
    - `authz.Rule.Feature` gates their operations (403 `feature_disabled`).
    - `Me.features`; the platform org has `features` and `features_in_effect`, and its PATCH takes
      `features`.
  - [x] **3d: Workspace scope.** A member whose membership lists workspaces sees only those screens
    (`authn.Caller.Workspaces`; nil means all, including support sessions).
    - Devices: list, get, patch, command and reboot answer 404 outside the scope. A scoped member can't
      move a screen out of it, and a claim must name a workspace in it (400 `invalid_reference`).
    - Groups, schedules and walls may add only screens in scope. Group and schedule edits keep the screens
      the member can't see, whatever the request lists.
    - Reports: uptime lists only screens in scope. The fleet report counts them, and its hourly history
      (kept per organization) is empty for a scoped member.
    - Workspaces themselves stay listed in full: names only.
- [x] **4. Clients.**
  - **Admin:**
    - Every content change sends `If-Match` with the version it builds on. A 412 opens one
      "Changed by someone else" dialog: reload (editors restart from the server's copy) or keep
      editing.
    - The playlist and layout editors show Draft / Published / Unpublished changes. They offer Publish
      (publisher) or Ask to publish (editor) only when that would change what screens show; the layout
      editor gains Publish.
    - `in_use` refusals are explained inside the delete dialog.
    - Labs pages and nav appear only for organizations that have them. The platform org overview has
      Labs feature switches.
    - Tests: Vitest for these, plus the e2e spec `content.spec.ts` (conflict dialog, publishing, the
      Labs toggle).
  - **Mobile:**
    - Layout, media and folder changes send `If-Match`. A conflict reloads and says so in the snackbar.
    - Signed-in POSTs carry an `Idempotency-Key` and are retried once, with the same key, on a network
      error.
    - Jest tests cover both.
- [x] **5. Docs and wrap-up.**
  - ADR 0011 (RLS keyed by settings, amending 0003).
  - Cloud README sections: Data, and Changing content safely.
  - Verified with `scratchpad/verify/run.sh` and the full e2e suite.

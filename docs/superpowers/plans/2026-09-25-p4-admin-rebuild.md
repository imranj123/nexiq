# P4 — Admin rebuild, platform console, org console


### Context

P3 left the web app working but plain. Specifically:
- One Vite bundle with the old hand-written `styles.css`, used by 17 org pages.
- A basic platform page (stats, org table, create, support session).
- Sign-in pages, with the SPA choosing a console from `/config.js`.
- `src/api/index.ts` is a ~450-line wrapper over openapi-fetch.

P4 turns that into the product people buy:
- A shadcn/ui design system and three separate consoles (platform, org, public), each its own bundle.
- Every API the backend exposes gets a UI.
- The few API gaps the UI needs get filled.
- Unit tests plus browser e2e run in CI.

### Findings that shape the plan

- **The shadcn registry is blocked** (ui.shadcn.com returns 403). Components are written by hand into
  `src/components/ui/`, following shadcn's new-york v4 source. `components.json` is still committed, for
  later CLI use.
- **The npm registry works.** Available versions: tailwindcss 4.3, @tailwindcss/vite 4.3, radix-ui 1.6.
- **CSP:** the Go CSP is `style-src 'self'`. Any library that injects a `<style>` element breaks under it.
  react-remove-scroll (used by Radix Dialog) does, and sonner may. Decision:
  - Go generates a per-request nonce and sends `style-src 'self' 'nonce-…'`.
  - The HTML carries `<meta name="csp-nonce">`, and `get-nonce`'s `setNonce` is called at boot.
  - `script-src 'self'` stays strict.
  - e2e fails on any `securitypolicyviolation`.
  - A library that can't take the nonce is replaced; for example, Radix Toast replaces sonner.
- **API gaps:**
  - Schedules and groups have no update/delete.
  - Workspaces are list-only.
  - Platform org detail can't list members or workspaces.
  - Inventory lacks get/unassign/retire.
  - There is no time series for the dashboard charts: devices have no activation time and no online history.
- **Deferred elsewhere, not in P4:**
  - MRR/ARR and Billing tabs (P9).
  - OTA history (P10).
  - QR claim links (P6); P4 claims by code.
  - Branding, since uploads need storage (P8).
  - Legal page text (P12); P4 ships the routes with placeholder copy.

### Tasks (one commit each, pushed after each)

**1. API additions** (Go; each change adds an authz policy entry, updates the golden file and matrix, and regenerates the spec and TS clients).
- Migration `00009`:
  - `devices.activated_at` (set on claim/assign; backfilled from `created_at` for active devices).
  - `fleet_snapshots(at, org_id NULL = platform, claimed, online)`.
- An hourly River job writes snapshots; maintenance keeps 90 days.
- New endpoints:
  - `GET /v1/platform/stats/series?days=30`: new orgs/day, activations/day, online hourly.
  - `GET /v1/reports/fleet?days=7`: org online/claimed trend for the Displays stat cards.
  - `GET /v1/platform/orgs/{id}/members` and `/workspaces`.
  - Workspaces create / rename / delete, at admin or above. Delete is refused while it holds screens.
  - Schedules: `PATCH`/`DELETE`, plus `group_ids` targets. Groups: `PATCH`/`DELETE`. Both via the existing
    `crud[...]` in `internal/api/catalog_ops.go` with patch types.
  - Inventory: `GET /v1/inventory/devices/{id}`, `POST …/unassign`, `POST …/retire`.
  - `search-audit` already filters `org_id`, which the org Audit tab reuses.

**2. Foundations** (`apps/admin`).
- **Dependencies:**
  - Styling: tailwindcss, @tailwindcss/vite, tw-animate-css, class-variance-authority, clsx, tailwind-merge.
  - UI: radix-ui, lucide-react, cmdk, sonner (only if nonce-clean), recharts.
  - Data and forms: @tanstack/react-query, @tanstack/react-table, react-hook-form, zod, @hookform/resolvers.
  - @dnd-kit/core + sortable, get-nonce.
  - Dev: msw, @playwright/test, @axe-core/playwright.
- **Multi-page build:**
  - `platform.html`, `org.html` and `public.html` each load `/config.js` and then `src/entries/<name>/main.tsx`.
  - Vite `build.rollupOptions.input` plus `build.manifest`.
  - `scripts/check-bundles.mjs` reads the manifest and fails if the org or public graph imports `src/features/platform`.
- **Vite dev plugin `hostEntry`:** HTML requests go to the entry for the Host (`admin.` → platform, `app.` → public,
  `<slug>.` → org), using `NEXIQ_BASE_DOMAIN` (default `nexiq.localhost`). The existing `/v1` and `/config.js`
  proxy stays.
- **Go `internal/web/web.go`:**
  - It serves the entry per host kind: platform → `platform.html`, public and api → `public.html`, tenant → `org.html`.
  - Falls back to `index.html`, or the not-built page.
  - Nonce CSP: a `__CSP_NONCE__` placeholder is replaced per request.
  - Tests are extended.
- **Design tokens** in `src/styles/globals.css`:
  - Tailwind v4 `@theme inline` over shadcn CSS variables in oklch.
  - `--primary` is NEXIQ orange (#e5561f light, #f26a35 dark, as the mobile iOS palette).
  - Fixed online green; amber warning; red destructive.
  - Radius 0.75rem base with larger card radii; pill primary buttons; IBM Plex (already self-hosted).
  - Theme provider: dark by default, plus light and system, stored in localStorage wrapped in try/catch.
- **`src/components/ui/`:** button, input, label, textarea, select, checkbox, switch, radio-group, dialog,
  alert-dialog, sheet, dropdown-menu, popover, command, tabs, table, badge, card, separator, skeleton, tooltip,
  avatar, breadcrumb, sidebar, scroll-area, toggle-group, progress, form, chart, sonner/toast.
- **API layer:**
  - `src/api/client.ts`: openapi-fetch, `credentials: same-origin`, the CSRF header, `ApiError`, and the
    401 hook moved from `index.ts`.
  - `src/api/query.ts`: QueryClient defaults (retry off for 4xx, problem → toast).
  - Per-feature query hooks call `client.GET/POST` directly, with key factories.
  - `src/api/index.ts` is deleted once nothing imports it.

**3. Shell and shared components** (`src/components/`).
- AppShell:
  - A collapsible grouped sidebar with Quick Create.
  - Breadcrumbs, a workspace switcher (org), and a ⌘K command palette (navigate plus actions).
  - A user menu: account security, sessions, and a theme toggle.
- Shared components: PageHeader, DataTable (TanStack: server cursor pagination, search, faceted filters,
  column visibility, row actions, CSV export), StatCard (trend badge), StatusBadge (tonal), ConnectedList
  (grouped rows), EmptyState, ConfirmDialog (type-to-confirm variant), a support-session banner, error
  boundary, 403/404 pages, and skeletons.
- `src/lib/permissions.ts` mirrors the role ranks, to hide actions a role can't take (the server still enforces).
- The P3 auth pages move to `src/features/auth/` on shadcn, shared by all three entries.

**4. Platform console** (`src/entries/platform`, `src/features/platform/*`).
- **Dashboard:**
  - KPIs: orgs, active orgs, new orgs over 30 days, claimed and online screens, accounts.
  - Charts (shadcn chart / Recharts): activations per day and online over time.
  - Recent audit, and system health from `/readyz`.
- **Organizations:**
  - A DataTable with search, status filter and pagination.
  - Create wizard: name, then slug (live `check-slug`), then plan, then owner email.
  - Detail tabs:
    - Overview: usage, suspension reason, and deleted-at with a restore countdown.
    - Members, Devices (inventory `org_id`), Workspaces.
    - Audit (`search-audit?org_id`).
    - Billing: a "P9" empty state.
  - Actions: rename, plan, MFA required; slug change (warns about links and emails); suspend or reactivate
    with a reason; type-to-confirm delete; restore; open a support session.
- **Inventory:** register; CSV import with a preview and a per-row result; filters (status, org, search);
  assign, unassign, retire. Device detail shows telemetry, with an OTA history placeholder for P10.
- **Staff:** list with MFA status; invite; change role; disable; pending invites.
- **Audit:** filters (action prefix, actor, org, date range), and CSV export of the filtered set.
- **Support sessions:** active and past; end one.

**5. Org console, part 1.** Every page is rebuilt on shadcn, reusing the existing query logic and the
`LayoutEditor` pointer-drag code. Pages:
- Displays: stat-card row with trends from `/v1/reports/fleet`; grid or table toggle; filters.
- Device detail and Claim (by code).
- Content with folders.
- Playlists, and the playlist editor with media items and dnd-kit reordering.
- Layouts, and the layout editor.

**6. Org console, part 2.**
- **Existing pages rebuilt:**
  - Widgets: editable via the existing PATCH.
  - Schedule:
    - create, edit and delete;
    - targets: screens or groups;
    - timezone picker;
    - week calendar view.
  - Approvals, Walls, Mesh.
  - Reports: charts plus CSV.
  - Activity.
- **New pages:**
  - Team: members, role, workspace scope, invites, remove; last-owner and owner-only errors shown inline.
  - Security: MFA setup/disable, recovery codes, sessions list and revoke-others, change password.
  - Settings: profile, org name, MFA required; branding is a P8 empty state.
  - Onboarding checklist on Displays, derived client-side: invite a teammate, claim a screen, create a
    playlist, assign it.

**7. Public app (`app.`).**
- Moved to shadcn: sign-in, org picker, find-your-workspace, verify email, reset password, and invite acceptance.
- Legal routes (`/terms`, `/privacy`) with placeholder copy. Signup waits for P9.

**8. Tests and CI.**
- **Vitest + RTL + MSW:**
  - Handlers are typed with `paths` from `schema.gen.ts`, via a small `http<Path,Method>` helper.
  - Covered: DataTable, forms (validation + problem mapping), permissions gating, each console's routing,
    and one smoke test per page.
- **Playwright e2e** (`apps/admin/e2e/`). It runs against the built bundle embedded in `nexiq-cloud all`, like
  production, so the real web handler and CSP are tested.
  - Base domain `nexiq.localhost`; Mailpit is used for invite links; TOTP comes from a helper.
  - Specs:
    - Sign-in on each host.
    - Platform creates an org → the owner opens the invite from Mailpit → accepts → enrolls MFA → sees the
      onboarding checklist.
    - Role limits: a viewer sees no create actions, and a direct API call returns 403.
    - Support session banner.
    - A slug change redirects (301).
    - axe with no serious or critical violations on each main page.
    - No CSP violations.
- **`ci.yml`:**
  - A new `e2e` job with Postgres and Mailpit services: build admin → copy `dist` to
    `cloud/internal/web/dist` → `go build` → run and seed → `npx playwright install chromium` → test.
    Traces are uploaded on failure.
  - It joins `ci-ok`, gated by the paths filter (admin, cloud).
  - The admin job adds `check-bundles`.

**9. Cleanup and docs.**
- Delete `src/styles.css`, the old `src/pages/*`, `src/App.tsx`, `index.html` and the `api/index.ts` wrapper.
- Update the admin README (structure, design system, adding a shadcn component by hand, e2e) and the
  root README.
- Tick the P4 plan boxes with notes.
- Full verification, commit and push.

### Status (2026-09-26)

- [x] **1. API additions**: `e4dc722`. Migration `00009`, hourly fleet snapshots (90 days), the series,
  fleet, members, workspaces, schedule/group edit and inventory endpoints, each with a policy entry.
- [x] **2. Foundations**, **3. Shell**, **4. Platform console**, **5–6. Org console**, **7. Public app**:
  `819be52`.
  - sonner is not used: it inserts an un-nonced `<style>`. A Radix Toast toaster takes its place.
  - Components were written by hand; the shadcn registry answers 403 from the build sandbox.
  - `@tanstack/react-table` stays on v8. DataTable searches, filters, sorts, pages and exports rows already
    loaded. Lists are read to the end through the cursor (org-sized lists are small); audit logs load a
    page at a time. Server-side paging comes when a list outgrows that.
  - Deferred as planned:
    - Billing tab and MRR/ARR (P9); OTA history (P10); QR claim (P6); branding (P8).
    - Legal text: routes ship with placeholder copy (P12).
    - Workspace scope is stored and shown, but only enforced in P5.
- [x] **8. Tests and CI**: `8ee73f6` (unit), `2501b4e` (e2e).
  - Unit tests:
    - Each entry's routes moved to `routes.tsx`, so tests render the real routing. The typed MSW helper
      is `api(method, path, reply)` in `src/test/server.ts`.
    - 73 tests: every page renders; sign-in (MFA, recovery code, enrollment); DataTable; permissions and
      role gating.
  - e2e: `e2e/serve.sh` builds, embeds and runs the cloud on a wiped database; 27 tests.
  - Bugs e2e found, all fixed:
    - The production bundle died on load, from a `vendor-react` ↔ `vendor-ui` chunk cycle.
      `check-bundles` now fails on any chunk cycle.
    - The Go 404 page broke its own CSP. It now carries a nonce.
    - Two links were marked by colour alone.
  - A session for the wrong console no longer loops through `/login`; it shows a 403 panel.
- [x] **9. Cleanup and docs**: the old app is deleted (`819be52`). The admin README is rewritten, the root
  README is updated, and `task test:e2e` is added.

### Critical files

- `apps/admin/{vite.config.ts,package.json,platform.html,org.html,public.html}`
- `apps/admin/src/{entries,features,components/ui,components,api,styles,lib}/`
- `cloud/internal/web/web.go` and its tests
- `cloud/internal/api/{catalog_ops.go,platform.go,team.go,inventory.go,reports.go}`
- `cloud/internal/authz/authz.go`
- `cloud/internal/store/*`
- `cloud/internal/jobs/jobs.go`
- `cloud/internal/db/migrations/00009_*.sql`
- `.github/workflows/ci.yml`

### Verification

- **Cloud:** `go test -race ./...`, golangci-lint, spec drift and the authz golden file.
- **Admin:**
  - lint, typecheck, prettier, vitest, build and `check-bundles`.
  - Playwright e2e locally against `nexiq-cloud all` with the embedded build; Chromium is at
    `/opt/pw-browsers/chromium-1194`.
- **Everything else:** the mobile typecheck and tests (generated schema), then the full
  `scratchpad/verify/run.sh`.
- **Manual pass in Chromium:** screenshots of each console in dark and light, and at phone width.

**Tooling notes:**
- Use `/root/go/bin/golangci-lint`.
- Export `NEXIQ_TEST_DATABASE_URL=postgres://nexiq:nexiq@localhost:5432/nexiq?sslmode=disable`.
- Start `dockerd` for the promtool check in `chart-check`.
- Browser e2e: Playwright is installed globally (`$(npm root -g)/playwright`), with Chromium at
  `/opt/pw-browsers/chromium-1194`. Run it against `nexiq-cloud all`, with `NEXIQ_BASE_DOMAIN=nexiq.localhost`
  and `NEXIQ_PUBLIC_PORT=5173`, plus Vite. `*.localhost` resolves, and `__Host-` cookies work over http there.

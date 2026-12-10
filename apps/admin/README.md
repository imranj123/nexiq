# NEXIQ web consoles

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

The browser side of NEXIQ, built once and served by the cloud itself. There are
three consoles, each its own bundle, and the host a page is loaded from decides
which one opens:

| Host              | Console                                                        | Entry                  |
| ----------------- | -------------------------------------------------------------- | ---------------------- |
| `<slug>.<domain>` | One organization's console: screens, content, schedule, team   | `src/entries/org`      |
| `admin.<domain>`  | The platform console (NEXIQ staff): organizations, inventory   | `src/entries/platform` |
| `app.<domain>`    | Sign in, pick an organization, the pages emails link to, legal | `src/entries/public`   |

Organizations never download platform code: `npm run build` fails if the org
or public bundle reaches `src/features/platform` (`scripts/check-bundles.mjs`).

## Development

Node.js 22+, and the cloud running (`task dev:deps dev:seed dev:cloud` from the
repo root). Then:

```bash
cd apps/admin
npm install
npm run dev
```

The cloud needs `NEXIQ_BASE_DOMAIN=nexiq.localhost`, which `task dev:cloud`
sets; browsers resolve `*.localhost` to this machine.

| Open                              | Console                                    |
| --------------------------------- | ------------------------------------------ |
| http://app.nexiq.localhost:5173   | Sign in, pick an organization, email links |
| http://acme.nexiq.localhost:5173  | The acme organization's console            |
| http://admin.nexiq.localhost:5173 | The platform console (staff only)          |

Vite serves the entry that matches the Host (the `hostEntry` plugin in
`vite.config.ts`) and proxies `/v1` and `/config.js` to the cloud at
`NEXIQ_CLOUD_URL` (default `http://localhost:8787`), keeping the Host header.
`/config.js` tells the page which kind of host it is on.

Sign-in uses a host-only session cookie (`__Host-nexiq_session`); the page
never holds a token. Every state-changing call carries
`X-Requested-With: nexiq`, which is the API's CSRF check. Signing in on `app.`
hands the session to the chosen organization's host through a one-time link.

### Demo credentials

Seeded by `task dev:seed` from the repo root (development only):

| Where                       | Email                                                 | Password              |
| --------------------------- | ----------------------------------------------------- | --------------------- |
| `acme.` or `app.`           | `owner@acme.test`                                     | `nexiq-demo-password` |
| `acme.` or `app.`           | `admin@`, `publisher@`, `editor@`, `viewer@acme.test` | `nexiq-demo-password` |
| `admin.` (platform console) | `boss@nexiq.test`                                     | `nexiq-dev-password`  |

Owners and staff always need a second factor. The demo owner's authenticator
secret is `JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP` (add it to any TOTP app, or run
`oathtool --totp -b JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP`); `boss@nexiq.test` sets
one up at first sign-in. Emails (invites, resets) land in Mailpit at
http://localhost:8025.

## Layout

```
src/
  entries/<console>/main.tsx    boots the console (entries/bootstrap.tsx)
  entries/<console>/routes.tsx  its routes; pages load lazily
  features/<area>/              pages and their queries (org, platform, public, auth, account)
  components/                   app shell, DataTable, StatCard, ConfirmDialog, errors, ...
  components/ui/                shadcn/ui components (Radix)
  api/                          client.ts (openapi-fetch), query.ts, schema.gen.ts
  lib/                          session, permissions, theme, CSP nonce, formatting, CSV
  styles/globals.css            Tailwind v4 and the design tokens
```

## Design system

[shadcn/ui](https://ui.shadcn.com) (new-york, on the `radix-ui` package) over
Tailwind v4, with lucide icons. The tokens in `src/styles/globals.css` are
OKLCH CSS variables: NEXIQ orange is `--primary`; there are fixed success
(online), warning and destructive colours. Dark is the default, with light and
system themes in the account menu. On top of shadcn's defaults: pill-shaped
primary buttons, tonal status badges (`StatusBadge`), grouped rows
(`ConnectedList`), larger radii, and IBM Plex served from this origin.

**Adding a component.** The shadcn registry isn't reachable from every build
environment, so components are copied into `src/components/ui/` by hand from
shadcn's new-york v4 source (`components.json` is kept for the CLI). Import
Radix from `radix-ui`, style with the tokens rather than raw colours, and keep
the file shadcn's shape so later updates diff cleanly.

**Content security policy.** The cloud serves the pages with
`script-src 'self'` and `style-src 'self' 'nonce-…'`, with a new nonce per
response in `<meta name="csp-nonce">`. Libraries that insert `<style>` elements
(Radix's scroll lock) get it through `get-nonce` (`src/lib/nonce.ts`). A library
that can't take the nonce can't be used; sonner was replaced with a Radix toast
for that reason. The e2e suite fails on any violation.

**Permissions.** `src/lib/permissions.ts` mirrors the server's role ranks
(viewer < editor < publisher < admin < owner) to hide what a role can't do.
The server still checks every request.

## API client

`src/api/client.ts` wraps [openapi-fetch](https://openapi-ts.dev/openapi-fetch/)
around types generated from the cloud's contract, `protocol/cloud-openapi.yaml`.
Pages call `client.GET/POST/...` through TanStack Query hooks in their
feature's `queries.ts`. After an API change, regenerate both apps' types:

```bash
npm run gen:api   # writes src/api/schema.gen.ts and apps/mobile/src/lib/api/schema.gen.ts
```

CI fails if the generated files differ from the contract. Errors are thrown
as `ApiError`, carrying the problem document's `code` and `request_id`.

## Tests

```bash
npm test          # Vitest + Testing Library + MSW
npm run e2e       # Playwright against the real cloud (below)
npm run lint
npm run typecheck
```

**Unit tests** render pages through the consoles' real route tables
(`renderPage` in `src/test/render.tsx`). The fake API (`src/test/server.ts`)
answers every list with an empty page; a test overrides what it needs with
`server.use(api("get", "/v1/widgets", {...}))`. Handlers are typed from the
contract, so a fixture that no longer matches the API fails to compile.

**End-to-end tests** (`e2e/`) run against `nexiq-cloud` with the consoles
embedded, as production serves them. `e2e/serve.sh` builds the consoles,
copies them into `cloud/internal/web/dist`, builds the cloud, **wipes the
database it is given** and seeds it, then runs everything on
`<host>.nexiq.localhost:8787`. It needs Go, Postgres and Mailpit (for the
invite emails):

```bash
task dev:deps
task test:e2e     # uses the nexiq_e2e database and port 8788
```

Run directly, `npm run e2e` takes `E2E_DATABASE_URL` (never one you want to
keep) and `E2E_PORT` (default 8787); `E2E_BUILD=0` reuses the last build. Traces of failures are in `e2e/.results`
(`npx playwright show-trace <trace.zip>`). Every test fails on a CSP
violation or an uncaught page error, and `a11y.spec.ts` fails on serious or
critical axe findings.

## Build

```bash
npm run build     # typecheck, build to dist/, check the bundles
```

The cloud image embeds `dist/` (`cloud/Dockerfile`). Vendor code is split into
cached chunks (`vendor-react`, `vendor-ui`, `vendor-charts`, ...);
`check-bundles` also fails the build if chunks import each other, which leaves
one of them undefined at load.

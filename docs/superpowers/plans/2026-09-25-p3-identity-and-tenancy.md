# P3 — Identity, Tenancy & Platform APIs — Implementation Plan

**Goal:** Replace "one user, one org, a role on the user" with the model in ADR 0001 and ADR 0002, and give the
platform its APIs:

- Global accounts with memberships in many organizations.
- Platform staff as a separate identity: MFA mandatory, no ambient access to tenants.
- Sessions bound to a host and an organization.
- MFA, the email flows and an audit trail.
- Organization lifecycle, staff management and support sessions, driven from `admin.<domain>`.

**Spec:** `docs/superpowers/specs/2026-09-25-production-platform-design.md` (P3); ADR 0001, 0002.

## Decisions made while planning

- **One account table, disjoint roles.** `users` is the global identity. An account is either a member of
  organizations or platform staff (`users.platform_role`), never both; a trigger enforces this. Staff
  therefore share the password, MFA and session code without being able to hold tenant access.
- **Hosts decide the tenant.** `NEXIQ_BASE_DOMAIN` (for example `nexiq.app`) splits hosts into kinds:

  | Host | Kind | Cookie sessions for | Also |
  |---|---|---|---|
  | `admin.<d>` | platform | staff only | |
  | `app.<d>` | public | an account without an org, only to pick one and hand off | |
  | `<slug>.<d>` | tenant | members of that org | a renamed slug answers 301 (web) or `org_moved` (API) |
  | `api.<d>` | api | none: bearer tokens only | the mobile app; `X-Org-Slug` must match the token's org |

  With no base domain (tests, one-host installs) every host behaves as `api`.
- **Web sessions:**
  - The session is a `__Host-nexiq_session` cookie, bound to the host that issued it.
  - Unsafe methods need `X-Requested-With: nexiq`, and a matching `Origin` when the browser sends one.
  - The API path stays `/v1` (ADR 0001 said `/api`; the P1 same-origin `/v1` already satisfies it).
- **Tokens:**
  - Bearer tokens work only where the host kind is `api`. Browsers never see a bearer token.
  - Mobile signs in to an **account session**, lists its organizations, then trades it for an
    **org session**.
  - The web does the same on `app.` through a one-time **handoff code** redeemed on `<slug>.`.
  - Session lifetimes, idle / absolute:

    | Session | Idle | Absolute |
    |---|---|---|
    | platform | 30 min | 12 h |
    | web org | 7 d | 30 d |
    | web account | 30 min | 1 h |
    | mobile account and org | 30 d | 90 d |

- **MFA is TOTP (RFC 6238) plus ten recovery codes.**
  - Secrets are sealed with AES-256-GCM under `NEXIQ_DATA_KEY`.
  - MFA is required for staff, for owners, and for everyone in an org that enforces it. An account that
    needs it and has none must enroll at its next sign-in.
  - Sign-in is two steps when MFA is involved: password → challenge → code.
- **Roles:** `owner`, `admin`, `publisher`, `editor`, `viewer`, plus an optional workspace scope on the
  membership.
  - The authz policy table in `internal/authz` names the allowed roles for every operation.
  - An operation missing from the table fails a test, and at startup.
  - Workspace-scope *enforcement on content* arrives with P5's typed tables. The records table keeps the
    workspace inside a JSON body. P3 stores, validates and returns the scope.
- **Mail:** `internal/mail` renders embedded text/HTML templates.
  - The API inserts a River job **in the same transaction** as the token it mails.
  - The worker sends over SMTP (`NEXIQ_SMTP_URL`, Mailpit in development).
- **Audit:** `audit_log` is append-only; a trigger refuses UPDATE and DELETE.
  - Every identity, membership, org lifecycle and support-session event lands there.
  - Actors are the user, the staff member (with the support session), or the system.
- **Support sessions:** a staff member starts one for an org with a reason and a duration of at most
  60 min. It is audited and yields a handoff code for `<slug>.`.
  - The tenant session it creates carries the support session id.
  - Access is `admin`-level for `platform_admin` and `viewer` for `platform_support`.
  - It ends early when revoked.
- **The identity migration is not N-1 compatible.** The P2 release reads `users.org_id` and `users.role`.
  Nothing is in production yet, so this migration restructures once rather than carrying dual writes; later
  migrations return to expand/contract.
- **Deferred:**
  - The org export job (a zip to object storage) lands with the storage package in P8.
  - The Team and Security pages and the platform console UI are P4. P3 ships the flows a user cannot work
    without: sign-in with MFA and enrollment, hand-off, forgot/reset password, accepting an invitation and
    email verification.

## Tasks

### Task 1 — Schema and store
- [x] Migration `00008_identity.sql`:
  - `users`: drop `org_id` and `role`; add `platform_role`, `email_verified_at`, `mfa_secret` (sealed),
    `mfa_enabled_at`, `password_changed_at`.
  - `memberships(org_id, user_id, role, workspace_ids)`.
  - `recovery_codes`.
  - `sessions`: add `org_id`, `kind` (web, mobile), `host`, `idle_expires_at`, `support_session_id`, `mfa_at`,
    `user_agent`, `ip`.
  - New tables: `login_challenges`, `handoff_codes`, `email_tokens`, `invites`, `support_sessions`,
    `audit_log` (append-only), `slug_history`.
  - `organizations`: add `deleted_at`, `suspension_reason`, `mfa_required`, `plan`.
  - The staff/membership disjointness trigger.
  - The one-shot move of `org_owner` / `workspace_editor` / `master_admin` into memberships and platform roles.
- [x] Store: accounts, memberships, sessions v2, challenges, handoff codes, email tokens, invites, support
  sessions, audit, slug history, org lifecycle; a `Tx` helper for writes that enqueue mail.
- [x] Tests for every store function, the triggers, and the migration of seeded legacy rows.

### Task 2 — Crypto and configuration
- [x] `internal/auth`:
  - TOTP, tested against the RFC 6238 vectors.
  - Recovery codes.
  - A secret box (AES-GCM, key id prefix for rotation).
  - `NeedsRehash`.
  - The password policy: 12–1024 characters, and not the email address.
- [x] Config: `NEXIQ_BASE_DOMAIN`, `NEXIQ_DATA_KEY` (required outside development), `NEXIQ_SMTP_URL`,
  `NEXIQ_MAIL_FROM`, `NEXIQ_PUBLIC_SCHEME`.

### Task 3 — Tenancy, sessions and authorization
- [x] `internal/tenancy`: host → kind and slug, and the redirect for renamed slugs.
- [x] Session resolution:
  - Cookie on web hosts, bearer on `api`.
  - Host and org binding; idle and absolute expiry with sliding refresh.
  - Suspended and deleted orgs are refused, and so are disabled accounts.
- [x] CSRF for cookie requests.
- [x] `internal/authz`: the role policy per operation ID, including platform and support policies.
- [x] The Huma middleware is rewritten on top of these three.
- [x] Matrix test: every operation × (owner, admin, publisher, editor, viewer, another org's owner, staff,
  support session, anonymous).

### Task 4 — Account APIs
- [x] Login and MFA:
  - Host-aware login.
  - MFA verify, and enrollment during sign-in, with recovery codes shown once.
  - Logout.
- [x] Account:
  - `GET /v1/me`, and the list of organizations.
  - The org session for mobile, and handoff create/redeem for the web.
  - Session list, revoke one, revoke the others.
  - Change password, which revokes other sessions.
  - MFA enroll, confirm and disable; regenerate recovery codes.
- [x] Email flows, each rate limited:
  - forgot and reset password;
  - verify email and resend;
  - find-my-workspaces (always 202, emails the list, enumerates nothing).
- [x] Argon2 rehash on sign-in.

### Task 5 — Mail
- [x] `internal/mail`: templates (invite, verify, reset, workspaces, security notice) and an SMTP sender with
  STARTTLS.
- [x] A River `SendEmail` job with retries.
- [x] Tests against an in-process SMTP server.

### Task 6 — Organization APIs
- [x] Members: list, change role or scope, remove. The last owner cannot be removed or demoted.
- [x] Invites: create, list, revoke, resend, accept (sets the password of a new account).
- [x] Org settings: rename, and enforce MFA.
- [x] The org audit log (owner and admin).

### Task 7 — Platform APIs
- [x] Organizations:
  - list, with search, status filter and pagination; get with usage counts;
  - create, which invites the owner;
  - rename, and change slug, which leaves a history entry and redirects;
  - suspend and reactivate with a reason;
  - soft delete, and restore within 30 days; a purge job runs after that.
- [x] Staff: list, invite, change role, disable.
- [x] Support sessions: start, list, end.
- [x] Audit search; dashboard stats.
- [x] Inventory: CSV import (serial, model), and search and filters on the list.

### Task 8 — Web
- [x] The Go web handler resolves the host:
  - an unknown slug gets a 404 page, and a renamed slug a 301;
  - `/auth/handoff` redeems a handoff code and redirects.
- [x] The admin SPA:
  - The API client uses cookies with `credentials: "same-origin"` and `X-Requested-With`; no token or
    X-Org-Slug.
  - Pages: login (with MFA challenge and enrollment), forgot and reset, accept invite, verify email.
  - The organization picker on `app.`.
- [x] Dev: `NEXIQ_BASE_DOMAIN=nexiq.localhost` in compose and the Taskfile; Vite keeps the Host when
  proxying.

### Task 9 — Mobile
- [x] Login gets an account token, with an MFA step when needed.
- [x] The organization picker (auto-selected when there is only one), then the org token.
- [x] Switching organizations; logout revokes both tokens.

### Task 10 — Tooling, contract and docs
- [x] `nexiqctl`:
  - `create-platform-admin`, which forces MFA enrollment at first sign-in;
  - an idempotent seed printing the dev TOTP secret.
- [x] Regenerate the OpenAPI document and both TS clients.
- [x] Docs: cloud README, ADR notes.
- [x] Full verification; commit and push.

## Done when

- The authz matrix covers every operation, and an unlisted operation fails the build.
- Cross-tenant access is impossible: cookie on the wrong host, token for another org, `X-Org-Slug` mismatch,
  suspended or deleted org, and a support session past its end.
- CSRF, session rotation (a new token on sign-in, MFA completion and support start) and every email flow are
  tested.
- Both apps sign in against the new flows, and all suites are green.

## Implementation notes

- Done as planned, with these differences:
  - The org export job is deferred to P8 (object storage), as decided above.
  - The admin app shows a minimal platform page (totals, organizations, create with owner invite, support
    sessions); P4 replaces it with the shadcn/ui console. Team and Security pages are P4 too.
  - Workspace-scope enforcement on content is P5.
- Found while building:
  - Huma leaves unexported embedded path-parameter structs unset, so they are exported
    (`OrgIDPath`, `UserIDPath`, …).
  - `devices.serial` gained a unique index (non-empty serials) for the CSV import.
  - `get-me` is `Signed` (any valid session, support sessions included).
  - The authz policy has a golden snapshot (`internal/authz/testdata/policy.golden`), so every policy change
    shows in review.
  - IP-address hosts and `localhost` resolve as the API host: phones and emulators reach a development
    machine by address.
  - Inventory search escapes LIKE wildcards; organization search now does too.
- Verified in Chromium against `nexiq-cloud all` + Vite on `*.nexiq.localhost`:
  - TOTP sign-in on a tenant host; the `__Host-` cookie holds across a reload; sign-out.
  - Sign-in on `app.` and the handoff into `acme.`.
  - Staff MFA enrollment with recovery codes, then the platform page.
  - A support session opening `acme.` with the staff banner, the code gone from the URL.
  - An unknown slug showing no sign-in form.
- The mobile flow (account token → second factor → organization → org token, switching, revocation) is
  covered by the client tests and the typecheck, including `parity.ts`; it still needs a run on a device,
  which this environment can't do.

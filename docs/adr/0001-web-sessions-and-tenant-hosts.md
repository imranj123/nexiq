# 0001 — Host-scoped cookie sessions for the web, org-bound bearer tokens for mobile

Status: Accepted · Date: 2026-09-25

## Context

Each organization is served at `<slug>.<domain>`, the platform console at
`admin.<domain>` and public pages at `app.<domain>`. The admin SPA kept an
opaque bearer token in `localStorage`, where any XSS can read it, and sent the
tenant in an `X-Org-Slug` header chosen by the client. Every tenant host is
*same-site* with every other (same registrable domain), so `SameSite` cookies
alone do not separate tenants.

## Decision

- The web app calls the API same-origin at `/api/*` on the host it was served
  from. The session is a `__Host-nexiq_session` cookie: `HttpOnly`, `Secure`,
  `SameSite=Lax`, `Path=/`, no `Domain` — so it is bound to exactly one host.
- The server resolves the tenant from the (trusted-proxy) `Host`, not from a
  client header, and the session row is bound to (user, org, host).
- CSRF: unsafe methods require an `Origin` in the allow-list for that host and
  a custom header (`X-Requested-With: nexiq`); SameSite is defence in depth only.
- Mobile uses an opaque bearer token bound to one org, chosen after login;
  `X-Org-Slug` must match the token's org or the request is refused.
- Moving between hosts (login on `app.` → `<slug>.`, support sessions, slug
  renames) uses one-time, short-lived handoff codes exchanged server-side.
- Non-production environments and user-uploaded content live on separate
  registrable domains, so they are never same-site with production.

## Consequences

Tokens are no longer readable by page scripts. Cross-host navigation needs the
handoff exchange. The API must know the environment's base domain and trusted
proxies.

## Implementation notes (P3)

- The API path is `/v1`, served same-origin on every web host; `/api` was not
  needed once the SPA and API shared the origin.
- The browser learns which console its host is from `/config.js`, which the
  cloud serves per host. Unknown slugs get a 404 page and renamed slugs a 301,
  before the app loads.
- IP-address hosts and `localhost` count as the API host (bearer only), so
  phones, emulators and node-address health checks reach the API without a
  name. They never get a cookie session.
- `Origin`, when sent, must equal the request's own host, and `Sec-Fetch-Site`,
  when sent, must be `same-origin`; together with the custom header this is the
  allow-list.

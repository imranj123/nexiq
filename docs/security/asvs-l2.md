# OWASP ASVS 4.0.3, level 2

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

How NEXIQ's cloud, consoles and apps meet each ASVS chapter at level 2, with where to look. **Gaps**
are listed with an owner and whether they block launch. Re-run this review before launch and after
any change to authentication, sessions or access control. Last pass: 2026-09-28 (P12).

| Chapter | How it's met | Where |
|---|---|---|
| V1 Architecture | Threat model; trust boundaries; one authorization policy per operation; tenancy enforced by the database | `docs/security/threat-model.md`, `authz.Policy`, ADR 0011 |
| V2 Authentication | Argon2id, 12–1024 characters, not the email; throttling per address and per account; TOTP with single-use codes and recovery codes; second factor required for owners, staff and on demand; the same answer whether or not an account exists; security notices by email | `internal/auth`, `api/identity.go`, `api/account.go` |
| V3 Sessions | Random tokens, stored hashed; `Secure; HttpOnly; SameSite=Lax` cookies per host; idle and absolute expiry; logout and revocation; all other sessions end on password change; sessions end with account deletion | `auth/token.go`, `authn`, `store/session.go` |
| V4 Access control | Deny by default (an operation without a policy panics at start); least-privilege roles; row-level security; staff access through audited support sessions; golden-tested policy | `authz`, `authz/testdata/policy.golden` |
| V5 Validation and encoding | Every request is validated against the OpenAPI schema (types, lengths, enums, formats); unknown fields are refused; React escapes output; the console's CSP; SSRF-safe fetching | `protocol/cloud-openapi.yaml`, `media/fetch.go`, `web` CSP |
| V6 Cryptography | Only standard library primitives: AES-256-GCM for sealed secrets, with key rotation; argon2id; P-256 device keys; TLS 1.2+ at the edge | `auth/secretbox.go`, `devicewire/identity.go` |
| V7 Errors and logging | RFC 9457 problems without internals; structured logs (no tokens, passwords or bodies); request ids end to end; an append-only audit log kept 2 years | `httpx/problem.go`, `store/audit.go`, migration 00021 |
| V8 Data protection | `Cache-Control: no-store` on API answers; tokens only in headers or cookies; personal data minimised; retention enforced (plays 13 months, audit 2 years); account deletion, and export (P12) | `api/api.go`, `store/plays.go`, `jobs/jobs.go` |
| V9 Communications | TLS at the edge with HSTS (preload as a go/no-go switch); devices over `wss`; presigned URLs over https; the only cleartext is the setup network, inside WPA2 | `httpx/middleware.go`, ADR 0016 |
| V10 Malicious code | Signed images, verified at deploy; signed OS bundles; lockfiles and scanners in CI; no dynamic code loading | `images.yml`, `deploy.yml`, `security.yml` |
| V11 Business logic | Limits locked in the transaction that uses them; approvals can't be self-approved; rollouts halt themselves; signup anti-automation | `store/billing.go`, ADR 0014, ADR 0015 |
| V12 Files | Direct uploads, with a declared size and type checked on completion; a separate content domain; conversion in an isolated worker; quota per organization | ADR 0013, `media` |
| V13 API | A code-first OpenAPI with drift checks; CSRF on unsafe methods; content types enforced (415); idempotency keys | `api`, `spec_test.go` |
| V14 Configuration | Security headers on every response; reproducible, pinned builds; SBOM and provenance; no secrets in the chart; the restricted Pod Security Standard | `httpx`, `images.yml`, `deploy/charts` |

## Gaps

| # | Requirement | Gap | Owner | Blocks launch |
|---|---|---|---|---|
| 1 | 2.1.7 breached passwords | Passwords aren't checked against a breach corpus (for example, k-anonymised HIBP) | Cloud | No, but do it within a quarter |
| 2 | 9.2.2 encrypted internal connections | The cloud doesn't insist on TLS to the database; it depends on the URL's `sslmode` | Operations | **Yes**: set `sslmode=verify-full` with the provider's CA in each environment's database URL (go/no-go) |
| 3 | 2.8.x / 3.x WebAuthn | No passkeys or security keys; TOTP only | Cloud | No |
| 4 | 7.1.3 / 7.2.x security event alerting | Sign-in throttling and refused device proofs are counted, but only device auth failures alert | Operations | No |
| 5 | 14.2.x third-party components | Dependency scanning runs, but nobody triages Renovate and osv findings on a schedule | Engineering | No: name an owner before launch |
| 6 | 1.14.x / 9.2.x external pen test | Not done yet | Security | **Yes** (go/no-go) |

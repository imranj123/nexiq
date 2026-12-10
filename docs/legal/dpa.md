> **Draft for counsel, not in force.** The operational annexes (processing, security measures,
> retention, subprocessors) are accurate as of 2026-09-28. The clauses are to be drafted on the EU
> Standard Contractual Clauses (and the UK addendum) by a lawyer.

# Data processing agreement

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Between the customer (controller) and Arshad Aiyoob / NEXIQ (processor; legal entity pending counsel), under the terms of service.

## Annex 1: the processing

| | |
|---|---|
| **Subject matter** | Providing the NEXIQ signage service |
| **Duration** | The term of the agreement, plus the retention periods below |
| **Nature and purpose** | Storing, converting and delivering content to the customer's screens; managing the customer's members; reporting on screens and plays |
| **Data subjects** | The customer's members (staff who use the consoles and app). People appearing in content the customer uploads |
| **Personal data** | Members: name, email, role, sessions (IP address, browser), activity. Content: whatever the customer uploads (images, video) |
| **Special categories** | None intended. The customer must not upload them without a lawful basis |

## Annex 2: security measures

- Every connection is encrypted in transit (TLS; `wss` for screens); passwords use argon2id;
  authenticator secrets are sealed with AES-256-GCM.
- Tenants are isolated by row-level security in the database, enforced for every query in an
  organization's scope.
- Access control is per role, and deny by default; staff access is through audited, time-limited
  support sessions with a second factor.
- An append-only audit log, kept 2 years.
- Uploaded content is served from a separate domain; media import is protected against SSRF.
- Signed releases for the cloud and the screen software; staged OS rollouts that halt themselves.
- Backups with 35-day point-in-time recovery, restored and checked monthly (RPO 5 minutes, RTO
  1 hour).
- Vulnerability disclosure (SECURITY.md), dependency and code scanning, and an annual external
  penetration test.
- A threat model (`docs/security/threat-model.md`) and an OWASP ASVS L2 review.

## Annex 3: subprocessors

As listed in [subprocessors.md](subprocessors.md), with 30 days' notice of changes and a right to
object.

## Annex 4: retention and deletion

As in the privacy notice. When the agreement ends, or an organization is deleted, its data is
deleted after 30 days, and from backups within their 35-day cycle. On request we certify deletion.

## Assistance

- Data subject requests: members can download and delete their own data in the product. We help
  with anything more within 10 business days.
- Breaches: we notify the customer without undue delay, and within 48 hours of becoming aware.

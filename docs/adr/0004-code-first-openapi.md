# 0004 — Code-first REST contract with Huma; OpenAPI 3.1 generated and committed

Status: Accepted · Date: 2026-09-25

## Context

`protocol/cloud-openapi.yaml` listed paths without schemas and had drifted from
the code; both clients hand-wrote their own (divergent) types. Go tooling for
hand-written OpenAPI **3.1** is weak (kin-openapi and oapi-codegen target 3.0).

## Decision

- Handlers are typed Huma v2 operations on the stdlib `ServeMux`. Huma
  validates requests, renders RFC 9457 `application/problem+json` errors and
  generates the OpenAPI 3.1 document.
- `nexiq-cloud openapi` writes `protocol/cloud-openapi.yaml`; CI fails if the
  committed file differs, and `oasdiff` blocks unapproved breaking changes.
- The admin and mobile apps generate their types with `openapi-typescript` and
  call the API through `openapi-fetch`.
- The device protocol is schema-first instead: JSON Schema 2020-12 under
  `protocol/device/`, referenced by an AsyncAPI 3.0 document, with fixtures
  validated by both the cloud and the daemon tests.

## Consequences

Handlers take Huma's request/response structs. The spec can no longer drift
from the implementation, and client type drift becomes a compile error.

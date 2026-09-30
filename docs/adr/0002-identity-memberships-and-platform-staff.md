# 0002 — Global users with org memberships; platform staff as a separate identity

Status: Accepted · Date: 2026-09-25

## Context

Today `users.email` is globally unique and each user has one `org_id`, so one
person cannot belong to two organizations. Agencies and resellers — a core
channel for signage — manage many customers. Master admins are ordinary rows
in `users` with a role that lets them act in any tenant, unaudited.

## Decision

- `users` is a global identity (email unique case-insensitively, password,
  MFA). `memberships(org_id, user_id, role, workspace_scope)` grants access.
  Org roles: `owner`, `admin`, `publisher`, `editor`, `viewer`.
- Platform staff (`platform_admin`, `platform_support`) are a separate
  identity: they sign in only on `admin.<domain>`, MFA is mandatory, and they
  have no ambient access to tenants. Tenant access is a time-boxed, audited
  support session started from the platform console.
- Sessions are bound to one org; "switching org" is a new session.

## Consequences

A data migration folds existing users into memberships. Every org-scoped query
checks membership, not `users.org_id`. Support access leaves an audit trail.

## Implementation notes (P3)

- Staff and members are disjoint by database trigger: a staff account can't
  hold a membership, and an account with memberships can't be made staff.
- A support session gives `admin` access for `platform_admin` and `viewer`
  for `platform_support`, lasts at most 60 minutes, and ends every session it
  created when it is ended early.
- The mobile app signs in to an account session, then swaps it for an org
  session (`POST /v1/account/org-session`); the web does the same through a
  handoff code. Workspace scope is stored and returned now and enforced on
  content with P5's typed tables.

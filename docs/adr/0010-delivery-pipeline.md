# 0010 — Build once, promote by digest; push-based Helm; Gateway API edge

Status: Accepted · Date: 2026-09-25

## Context

The repository is private on a personal GitHub account, so GitHub's native
environment approvals, environment secrets and CodeQL may be unavailable.
`kubernetes/ingress-nginx` reached end-of-life on 2026-03-24 and no longer
receives security fixes.

## Decision

- Images are built once per `main` commit, signed (cosign keyless), attested
  (SBOM + provenance) and promoted to staging and production **by digest** —
  a release retags a tested digest, it never rebuilds.
- Deployments are push-based `helm upgrade --atomic` from GitHub Actions.
  Production credentials come from cloud OIDC trust limited to the deploy
  workflow on `platform-v*` tags; production promotion is a manual dispatch
  restricted to `PROD_DEPLOYERS` and to digests marked `staging-verified`.
  Native GitHub environments are used when the plan provides them.
- The edge is Kubernetes Gateway API (Envoy Gateway by default; the chart only
  depends on `gatewayClassName`), with cert-manager wildcard certificates.
- Security scanning uses free tools (gitleaks, Semgrep, osv-scanner, Trivy,
  zizmor); CodeQL runs when `ENABLE_GHAS=true`.
- OS images build on a self-hosted runner that keeps Buildroot caches; it runs
  only trusted triggers, never pull requests.

## Consequences

No GitOps controller to operate. Promotion is auditable through the deploy
workflow's run history and the `staging-verified` markers.

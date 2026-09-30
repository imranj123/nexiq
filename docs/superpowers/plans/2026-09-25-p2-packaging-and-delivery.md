# P2 — Packaging & Continuous Delivery (+ OS pipeline v1) — Implementation Plan ✅

**Goal:** Make the cloud deployable on any Kubernetes cluster by one Helm chart. A merge to `main` produces
signed, attested images once and promotes them by digest: dev automatically, staging on a `platform-v*`
tag, and production by a restricted manual dispatch. Appliance images build on the self-hosted runner.

**Spec:** `docs/superpowers/specs/2026-09-25-production-platform-design.md` (P2, CI/CD & environments).

## Decisions made while planning

- **No third-party actions in delivery.** Delivery uses plain CLIs on the hosted runners, which avoids
  hash-pinning actions we cannot audit here and keeps the supply chain small:
  - `docker buildx` builds the images.
  - cosign and helm are installed from pinned releases through the Go module proxy or official
    download checksums.
  - The Trivy and git-cliff images are pinned by digest.
  - First-party `actions/*` stay ref-pinned per `.github/zizmor.yml`.
- **Multi-arch without emulation.** The Node and Go stages run on the build platform and cross-compile
  for amd64 and arm64. The final distroless stage only copies files, so no QEMU is needed.
- **Cluster access is pluggable and has no long-lived production credential.**
  - `deploy/scripts/cluster-login.sh` exchanges the GitHub OIDC token with EKS, GKE or AKS using the CLIs
    preinstalled on the runner.
  - For dev and staging only, a kubeconfig secret is also accepted.
- **Promotion markers live in the registry.** A digest that passed staging gets the tag
  `staging-verified-<version>`, and production deploys refuse any version without it.
- **`nexiq-cloud check <url>`** is a tiny HTTP probe. The images are distroless (no curl), so Helm
  tests and container health checks need their own probe.

## Tasks

### Task 1 — Chart `deploy/charts/nexiq`
- [x] `Chart.yaml`, `values.yaml` and `values.schema.json`. Images are referenced by digest, falling back to the tag.
- [x] Deployments for api, gateway and worker (one image, a different command each):
  - Probes on the admin port.
  - Hardened security context: nonroot, read-only root, no capabilities, RuntimeDefault seccomp.
  - `GOMEMLIMIT` and `GOMAXPROCS` taken from the container's limits.
  - Topology spread across nodes.
- [x] Gateway draining: termination grace is at least delay + drain + margin, and the shutdown settings in
  the configmap are derived from it.
- [x] Services, HPAs for api and gateway, and PDBs for all three.
- [x] The migrate Job runs as a `pre-install,pre-upgrade` hook and must succeed before any pod rolls.
- [x] Config and secrets:
  - A ConfigMap for the `NEXIQ_*` settings.
  - `existingSecret` or an ExternalSecret for `NEXIQ_DATABASE_URL`.
  - A ServiceAccount without an API token.
- [x] Edge: Gateway API HTTPRoutes (admin, app, tenants, api, devices), an optional Gateway, and an optional
  cert-manager Certificate. The legacy `api.<domain>/v1/device/ws` routes to the gateway.
- [x] NetworkPolicy, plus ServiceMonitor, PrometheusRule and a Grafana dashboard when the operator is present.
- [x] `helm test` smoke: `nexiq-cloud check` against the API and every replica type's readiness.

### Task 2 — Environments and cluster
- [x] `deploy/environments/{dev,staging,production}.yaml`: domains, replicas, resources and flags.
- [x] `deploy/cluster/helmfile.yaml` with pinned chart versions:
  - Gateway API CRDs and Envoy Gateway
  - cert-manager (DNS-01), external-dns, external-secrets
  - kube-prometheus-stack, Loki, Tempo
  - CloudNativePG and MinIO for dev

### Task 3 — CI for the chart
- [x] `helm lint` and `helm template` for every environment.
- [x] kubeconform, strict, including the Gateway API and Prometheus CRD schemas.
- [x] kind: install Postgres and the chart built from this commit's image, run `helm test`, then upgrade to
  check that the migrate hook re-runs safely.

### Task 4 — `images.yml`
- [x] Runs on push to `main` and through `workflow_call`.
- [x] Builds `nexiq-cloud` for linux/amd64 and arm64 and pushes `ghcr.io/<owner>/nexiq-cloud:sha-<sha>`.
- [x] Attaches SBOM and max-mode provenance attestations.
- [x] Signs keyless with cosign.
- [x] Gates on Trivy: a fixable CRITICAL fails the build.
- [x] Records the digest in the job summary and outputs.

### Task 5 — `deploy.yml`
- [x] Triggers:
  - `workflow_run` of images on main deploys to dev.
  - A `platform-v*` tag deploys to staging.
  - A dispatch with (`production`, version) deploys to production, only for actors listed in `PROD_DEPLOYERS`
    and only for a `staging-verified` digest.
- [x] Each deploy:
  - verifies the signature with `cosign verify` (certificate identity limited to `images.yml` in this repository)
  - logs in to the cluster
  - runs `helm upgrade --install --rollback-on-failure --wait --timeout 15m` with the digest pinned (Helm 4 renamed `--atomic`)
  - smoke-tests: the public OpenAPI document and a sign-in when canary credentials exist
- [x] Staging then tags the digest `staging-verified-<version>`.
- [x] `environment:` is declared when `USE_GH_ENVIRONMENTS=true`.

### Task 6 — `release.yml`
- [x] Dispatch with a train: `platform`, `device` or `mobile`.
- [x] git-cliff (`--include-path` per train) computes the next version and the changelog.
- [x] A GitHub App token (`actions/create-github-app-token`) creates the tag and the Release, so tag
  workflows still run.
- [x] A platform release retags the tested `sha-*` digest as `v*`, with no rebuild.

### Task 7 — OS pipeline v1
- [x] `os-image.yml` on `[self-hosted, linux, buildroot]`:
  - Triggers: nightly for every board, `device-v*` tags, and dispatch. Never on pull requests.
  - Keeps Buildroot volumes between builds.
  - Runs `verify-image.sh` and a QEMU boot smoke test.
  - Release assets: `sdcard.img.xz`, `SHA256SUMS`, and legal-info with an SBOM.
- [x] `/usr/lib/nexiq/channel.env` per channel (dev, beta, stable) sets the cloud URL, replacing the value
  hardcoded in `nexiqd.service`.
- [x] `NEXIQ_OS_VERSION` and the git SHA are stamped into `/etc/os-release`.
- [x] `development` and `release` flavors, with root login only in development.
- [x] Prebuilt-engine defconfigs as the production variant for every board; `os/tests` extended.
- [x] `image.yml` retires; the plain hosted build moves under `os-image.yml` dispatch as a fallback.

### Task 8 — Docs
- [x] `deploy/README.md`:
  - Bootstrapping a cluster (helmfile), DNS and certificates.
  - OIDC trust per provider, limited to `deploy.yml` on `refs/tags/platform-v*`.
  - Secrets and the first master admin.
  - Promotion, and the rollback runbook.
- [x] `deploy/runners/README.md`: registering the self-hosted runner and hardening it (trusted triggers only),
  cache volumes, and the PKCS#11 signing setup (P7).

## Notes from the implementation

- **Readiness bug fixed.** `/readyz` used to pass before the public listener
  opened, because the admin listener starts first. Kubernetes would then have
  routed traffic into a connection-refused gap on every rollout. Readiness now
  includes a `started` check, and `internal/app/app_test.go` pins it: the test
  fails without the fix.
- **The Go runtime sizes itself.**
  - `obs.SetMemoryLimit` sets `GOMEMLIMIT` to 90% of the cgroup memory limit,
    before argon2 sizes its slots.
  - Go 1.25+ already follows the CPU limit.
  - The chart therefore needs no downward-API arithmetic.
- **Migrate hook and secrets.**
  - The migrate hook inlines its settings and uses the namespace's default
    account without a token. Everything it needs therefore exists before the
    first install.
  - An ExternalSecret is itself a pre-install hook with `creationPolicy: Orphan`,
    so recreating it on each deploy never deletes the Secret running pods use.
  - `database.secretKeyRef` lets dev read CloudNativePG's Secret directly.
  - `db.Migrate` is tested to be a no-op on a newer schema, which makes rolling
    forward to the previous digest safe.
- **Supply chain.**
  - Delivery uses plain CLIs: buildx, cosign v3, helm v4, git-cliff (installed
    from PyPI) and Trivy.
  - Secrets are only ever named explicitly, one step per environment
    (zizmor-clean).
  - The only third-party-owned action is `actions/create-github-app-token`,
    limited to `contents: write`.
- **OS.**
  - Prebuilt-engine defconfigs now exist for every board. They were generated
    with the repository's own generator against the pinned Buildroot commit; a
    regenerated existing defconfig came out byte-identical.
  - `os/tests/release-build.sh` runs the real `post-build.sh` for both flavours
    and every channel.
- **Deferred.** The `nexiq-media-worker` Deployment arrives with P8, and
  `nexiq-sim` with P6.
- **Not verified in the sandbox:**
  - The kind install: nested containers cannot start there (runc fails), so it
    runs in CI only.
  - The cluster add-on chart versions in `deploy/cluster/helmfile.yaml.gotmpl`:
    the chart repositories are blocked by the sandbox's network policy. They
    are pinned to known releases and tracked by Renovate; `helmfile deps` fails
    loudly on a wrong one.
  - Real deploys: they need a cluster, DNS and OIDC trust (`deploy/README.md`).

## Done when

- `helm lint`, `helm template` and kubeconform pass for all three environments.
- The kind install passes `helm test`, and an upgrade re-runs migrations safely.
- `images.yml` produces a signed, attested multi-arch image.
- `deploy.yml` verifies the signature before every deploy and refuses a production version without
  `staging-verified`.
- A nightly OS build runs once the runner is registered.
- Needs user action: a cluster, DNS zones, OIDC trust and the runner (listed in `deploy/README.md`).

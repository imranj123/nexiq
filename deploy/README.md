# Deploying NEXIQ

The cloud runs on any Kubernetes cluster (EKS, GKE, AKS or your own) from one
Helm chart. For a **single Ubuntu VPS** with Docker Compose, see
[SINGLE-VPS-PRODUCTION.md](./SINGLE-VPS-PRODUCTION.md). A merge to `main` builds and signs one image. That image is then
promoted by digest, and never rebuilt:

```text
merge to main ──► images.yml ──► deploy.yml ──► dev           (automatic)
release.yml (platform) ──► platform-vX tag ──► deploy.yml ──► staging (automatic)
                                                 └─ marks the digest staging-verified-vX
maintainer dispatch (from the tag) ──► deploy.yml ──► production
```

| Path | What it is |
|---|---|
| `charts/nexiq/` | The app chart: api, gateway and worker Deployments, the migrate hook, routes, policies, alerts, dashboard, `helm test` |
| `environments/` | Values per environment (`common.yaml`, then `dev`, `staging` or `production`) |
| `cluster/` | One-time cluster add-ons (helmfile) and the `platform` chart: the shared Gateway, the wildcard certificate, the secret store |
| `scripts/` | `cluster-login.sh` (OIDC to EKS/GKE/AKS), `smoke.sh`, `chart-check.sh`, `kind-smoke.sh` |
| `runners/` | The self-hosted runner that builds appliance images |

## What a deploy does

1. **Plan.** Resolves the version to a digest. A production deploy is refused unless
   all of these hold:
   - the actor is listed in `PROD_DEPLOYERS`;
   - the run was dispatched from the release tag;
   - the digest equals the one staging tagged `staging-verified-<version>`.
2. **Verify.** `cosign verify` accepts only a keyless signature made by
   `images.yml` on `main` in this repository.
3. **Log in.** The job's OIDC token is exchanged for short-lived cluster access
   (see below). Production has no stored credential of any kind.
4. **Upgrade.** Runs `helm upgrade --install --rollback-on-failure --wait --timeout 15m`
   with the digest pinned.
   - The migrate Job is a pre-upgrade hook. If it fails, nothing is rolled out
     and the running release is untouched.
   - Pods also refuse readiness while the schema is behind, so old code never
     runs on a schema it does not know.
5. **Smoke test.** `helm test` checks every component's readiness and the API
   contract from inside the cluster. `scripts/smoke.sh` then checks DNS, TLS, the
   edge and the device route, plus a canary sign-in when credentials are set.
6. **Promote.** A successful staging deploy tags the digest `staging-verified-<version>`.

## One-time setup

### 1. Cluster add-ons

Fill in `cluster/values/<env>.yaml`:
- the domain;
- the DNS provider, for both external-dns and the cert-manager DNS-01 solver;
- the secret-store provider and its workload-identity annotations.

Then apply the add-ons:

```bash
helmfile -f deploy/cluster/helmfile.yaml.gotmpl -e staging apply
```

This installs:
- Envoy Gateway (Gateway API);
- cert-manager, external-dns and External Secrets;
- kube-prometheus-stack, Loki and Tempo;
- the `platform` chart, which creates:
  - the `public` Gateway in namespace `edge`;
  - a wildcard certificate for `<domain>` and `*.<domain>`;
  - the `cloud-secrets` ClusterSecretStore;
  - the `nexiq` namespace, which enforces the restricted Pod Security Standard;
  - the `nexiq-critical` PriorityClass.

dev also gets CloudNativePG and a one-instance `nexiq-db` cluster.

Chart versions are pinned in the helmfile and kept current by Renovate.

### 2. DNS

external-dns creates records for every route hostname, including the wildcard
for organization consoles. The zone for each environment's domain must be
delegated to the DNS provider it manages.

Each environment gets its own registrable domain, so cookies and certificates
never cross environments:

| Environment | Domain |
|---|---|
| production | `nexiqcloud.com` |
| staging | `nexiq-staging.app` |
| dev | `nexiq-dev.app` |

Hosts under each domain:
- `admin.` — the platform console
- `app.` — sign-up and sign-in
- `<slug>.` — organization consoles
- `api.` — the mobile app's API, and the socket for daemons already shipped
- `devices.` — the device gateway

### 3. Database and secrets

Staging and production use a managed PostgreSQL 16 with point-in-time
recovery. Store its URL in the cloud secret manager under the key that
`environments/<env>.yaml` names (`nexiq/<env>/database`, property `url`). The
chart's ExternalSecret syncs it into the `nexiq-env` Secret.

For the pool sizes, each process opens two pools of up to `databaseMaxConns`
(a platform pool and a tenant pool; see below). Keep
`2 × databaseMaxConns × maxReplicas`, summed over api, gateway and worker,
under the database's `max_connections`.

dev reads CloudNativePG's `nexiq-db-app` Secret directly.

#### Database roles

The URL's login must be an **ordinary role**: not a superuser, and without
`BYPASSRLS`. Every organization's rows are behind row-level security (ADR
0011), and Postgres skips it for those roles. Outside development the cloud
refuses to start with such a login ("the database login bypasses row-level
security"). CloudNativePG's `app` user is already ordinary. On a managed
database, create one as the administrator the provider gives you:

```sql
CREATE ROLE nexiq LOGIN PASSWORD '…';
CREATE DATABASE nexiq OWNER nexiq;
```

The same login owns the schema, so it runs the migrations too (the migrate
Job). No other role or grant is needed: the cloud opens a *platform* pool
(connections marked `app.scope=platform`, for sign-in, devices, the platform
console and jobs) and a *tenant* pool whose transactions see one
organization at a time. PostgreSQL 15 or newer is required.

### 4. Media bucket and content domain

Media lives in an S3-compatible bucket (ADR 0013). The chart doesn't
create it: make one per environment, then set `storage` in
`environments/<env>.yaml`.

| Value | What |
|---|---|
| `storage.bucket` | the bucket's name |
| `storage.endpoint` | the S3 API the cloud calls; empty for AWS S3 in `storage.region` |
| `storage.publicEndpoint` | where browsers and screens fetch from: the content domain, https |
| `storage.pathStyle` | `true` for servers that want `endpoint/bucket` addressing (MinIO, RustFS, most non-AWS) |

**Credentials.** Prefer the platform's workload identity (IRSA, GKE Workload
Identity): with no keys set the SDK finds it. Otherwise add
`NEXIQ_S3_ACCESS_KEY` and `NEXIQ_S3_SECRET_KEY` to the environment's secret.
The api, gateway, worker and media worker need `GetObject`, `PutObject`,
`DeleteObject`, `ListBucket`, `CreateMultipartUpload`, `UploadPart`,
`ListParts`, `CompleteMultipartUpload`, `AbortMultipartUpload` and
`CopyObject` on the bucket, and nothing else.

**Content domain.** Put a CDN in front of the bucket on a domain of its own,
a separate registrable domain and never a host under the console's domain,
so an uploaded file can never run as the console's origin or read its
cookies:

| Environment | `publicEndpoint` |
|---|---|
| production | `https://content.nexiq-usercontent.net` |
| staging | `https://content-staging.nexiq-usercontent.net` |
| dev | `https://content-dev.nexiq-usercontent.net` |

The CDN must forward the query string (the presigned signature) and the
`Range` header, keep `Range` in its cache key or pass ranged requests to the
origin, and must not cache 403s. The console's Content-Security-Policy
allows media from this origin and nothing else, so it must match the URLs the
bucket signs: check a thumbnail loads in the console after any change.

**CORS.** Browsers upload parts to the content domain directly. The bucket
(or the CDN, if it answers CORS itself) needs:

```json
[{
  "AllowedOrigins": ["https://*.nexiqcloud.com"],
  "AllowedMethods": ["PUT", "GET", "HEAD"],
  "AllowedHeaders": ["*"],
  "ExposeHeaders": ["ETag"],
  "MaxAgeSeconds": 3600
}]
```

with each environment's own domain. Without `ExposeHeaders: ETag` every
browser upload fails with "the storage server hid the part's ETag".

**Lifecycle.** Add a rule that aborts incomplete multipart uploads after
2 days. The media worker's hourly sweep aborts uploads nobody finished
after 24 hours; the rule catches any it missed while down. Don't expire
objects by age: `media/` and `thumbs/` are kept until the media is
deleted, and the sweep removes what nothing names.

**The media worker** is its own Deployment (`mediaWorker` values), using
the `nexiq-media-worker` image. `mediaWorker.workDirSize` (10Gi by default)
holds an original and its renditions while one is processed, so keep it over
twice the largest upload (4 GiB). `mediaWorker.concurrency` is how many files
a pod converts at once; add replicas rather than raising it, since ffmpeg
uses every core. Set `mediaWorker.clamavAddr` to a clamd's `host:port` to
scan every file.

### 5. GitHub → cluster trust (OIDC)

Create a deploy identity per environment. Trust GitHub's OIDC issuer
`https://token.actions.githubusercontent.com` for this repository only, and
narrow production to the deploy workflow running on a release tag:

| Claim | dev / staging | production |
|---|---|---|
| `sub` | `repo:arshadaiyoob/digi-menu:*` | `repo:arshadaiyoob/digi-menu:ref:refs/tags/platform-v*` |
| `job_workflow_ref` | — | `arshadaiyoob/digi-menu/.github/workflows/deploy.yml@refs/tags/platform-v*` |

Per provider:
- **EKS:** an IAM role whose trust policy has these conditions on the
  `token.actions.githubusercontent.com` provider, with audience `sts.amazonaws.com`.
  Map the role to a namespace-scoped RBAC group through an EKS access entry.
- **GKE:** a workload identity pool provider with an attribute condition on
  `assertion.sub` and `assertion.job_workflow_ref`. Let it impersonate a service
  account that has `container.developer` on the cluster.
- **AKS:** an app registration with federated credentials for these subjects, and
  Azure RBAC on the cluster.

Then describe each cluster in a repository variable, `DEV_CLUSTER`,
`STAGING_CLUSTER` or `PROD_CLUSTER`. The formats are at the top of
`scripts/cluster-login.sh`, for example:

```json
{"provider":"eks","name":"nexiq-prod","region":"eu-west-1","role_arn":"arn:aws:iam::123456789012:role/nexiq-deploy-prod"}
```

A dev or staging cluster may use `{"provider":"kubeconfig"}` with a
`DEV_KUBECONFIG` or `STAGING_KUBECONFIG` secret instead. Production refuses it.

An environment without a `*_CLUSTER` variable is skipped with a notice, so
merges stay green until it exists.

### 6. Repository variables and secrets

| Name | Kind | Purpose |
|---|---|---|
| `DEV_CLUSTER`, `STAGING_CLUSTER`, `PROD_CLUSTER` | variable | Cluster access, as above |
| `PROD_DEPLOYERS` | variable | GitHub logins allowed to deploy production, comma-separated |
| `RELEASE_APP_ID` | variable | The GitHub App that pushes release tags; it needs Contents: write |
| `RELEASE_APP_PRIVATE_KEY` | secret | Its private key |
| `DEV_KUBECONFIG`, `STAGING_KUBECONFIG` | secret | Optional, instead of OIDC |
| `<ENV>_SMOKE_EMAIL`, `<ENV>_SMOKE_PASSWORD`, `SMOKE_ORG` | secret, secret, variable | Optional canary account for the post-deploy sign-in |
| `USE_GH_ENVIRONMENTS` | variable | `true` once the plan supports environments; the deploy job then declares one, so native approvals apply |

Runtime secrets are never stored in GitHub: database, Stripe, SMTP, storage
and session keys all come from the cloud secret manager.

### 7. The first platform administrator

```bash
kubectl -n nexiq exec -i deploy/nexiq-api -- \
  nexiqctl create-platform-admin -email you@example.com < password.txt
```

Then sign in at `https://admin.<domain>`: platform staff set up an
authenticator app at their first sign-in. Further staff are invited from the
console.

## Releasing and promoting

1. **Cut the release.** In Actions, run Release with train `platform`. Use
   dry-run first to review the version and notes.
   - It retags the image `main` already built as `vX.Y.Z` and pushes
     `platform-vX.Y.Z`.
   - The tag deploys to staging.
2. **Deploy to production.** In Actions, run Deploy:
   - Use workflow from: `platform-vX.Y.Z` (the tag, not a branch).
   - environment: `production`.
   - version: `vX.Y.Z`.

## Rollback runbook

**A failed deploy rolls itself back.** `--rollback-on-failure` restores the
previous release when the rollout or the wait fails. A failed migration hook
never rolls anything out.

**To roll back a deploy that succeeded but misbehaves**, prefer rolling forward
to the previous version through the same path:

```bash
# Actions → Deploy → Use workflow from: platform-v<previous>, environment, version v<previous>
```

It is verified, and it runs the previous release's migrate hook. That hook is a
no-op on the newer schema, because migrations are expand/contract and a
release accepts a schema up to one release ahead.

In an emergency, with cluster access:

```bash
helm history nexiq -n nexiq
helm rollback nexiq <revision> -n nexiq --wait
```

**Rehearse this before launch:** deploy vN+1 to staging, roll forward to vN,
and confirm `helm test` passes.

**Never roll the database back.** Schema changes are forward-only. Recover
data through point-in-time recovery into a new instance, not by reverting
migrations.

## Local checks

```bash
deploy/scripts/chart-check.sh                     # lint, render every env, schemas, alert rules
IMAGE=nexiq-cloud:dev deploy/scripts/kind-smoke.sh  # needs docker, kind, kubectl, helm
```

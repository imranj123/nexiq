# nexiq Helm chart

Deploys the NEXIQ cloud from one image in three Deployments:
- **api:** the HTTP API and the embedded web apps;
- **gateway:** device websockets;
- **worker:** background jobs.

Before every install and upgrade, a migrate hook runs. Environments layer
their values from `deploy/environments/`, and `deploy.yml` deploys them. See
[deploy/README.md](../../README.md).

```bash
helm upgrade --install nexiq deploy/charts/nexiq -n nexiq --create-namespace \
  -f deploy/environments/common.yaml -f deploy/environments/staging.yaml \
  --set image.digest=sha256:… --set image.tag=v1.2.3 \
  --rollback-on-failure --wait --timeout 15m
helm test nexiq -n nexiq
```

`values.yaml` documents every setting, and `values.schema.json` rejects
unknown keys.

## What it creates

| Object | Notes |
|---|---|
| Deployments `-api`, `-gateway`, `-worker` | Hardened pods:<ul><li>non-root, read-only root filesystem, no capabilities, `RuntimeDefault` seccomp</li><li>no service-account token</li><li>spread over zones and nodes</li></ul>The termination grace period is derived from `shutdown.{delaySeconds,drainSeconds,finishSeconds}`, so the gateway can move its devices before it exits |
| Services | `http` (8787) for api and gateway; `admin` (9090, probes and metrics) for all three |
| HPAs, PDBs | HPA for api (on by default) and gateway (off by default: sockets do not rebalance); PDBs with `maxUnavailable: 1` |
| Job `-migrate` | A `pre-install,pre-upgrade` hook. If it fails, the release is not rolled out |
| ConfigMap `-config` | Non-secret `NEXIQ_*` and `OTEL_*` settings |
| Secrets | One of:<ul><li>`secrets.existingSecret`</li><li>an ExternalSecret (`secrets.externalSecret`), itself a hook so it exists before migrations</li><li>`database.secretKeyRef` for an operator-made database Secret</li></ul> |
| HTTPRoutes (`edge.enabled`) | `admin.`, `app.` and `*.` go to api. `api.` goes to api, with the legacy device socket going to the gateway. `devices.` goes to the gateway. Optionally a Gateway and a cert-manager Certificate |
| NetworkPolicies | The public port is limited to the edge's namespaces and the admin port to monitoring's. The release's test pods are allowed |
| ServiceMonitor, PrometheusRule, dashboard | With the Prometheus operator and Grafana's dashboard sidecar |
| `helm test` | Readiness of every component and the served OpenAPI document |

## Checks

```bash
deploy/scripts/chart-check.sh   # lint, every environment through kubeconform, promtool on the rules
deploy/scripts/kind-smoke.sh    # install, upgrade and a failing migration in kind
```

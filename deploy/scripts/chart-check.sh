#!/usr/bin/env bash
# Static checks of the NEXIQ chart and the cluster layer: helm lint, then every
# environment (and every optional feature) rendered and validated against the
# Kubernetes and CRD schemas, and the alert rules checked and unit-tested by
# promtool.
#
# Needs helm, kubeconform, yq (mikefarah) and, for the rules, docker (or
# PROMTOOL=path).
set -euo pipefail
cd "$(dirname "$0")/.."

KUBE_VERSION="${KUBE_VERSION:-1.33.0}"
CRD_SCHEMAS='https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json'
# renovate: datasource=docker depName=prom/prometheus
PROMETHEUS_IMAGE="${PROMETHEUS_IMAGE:-prom/prometheus:v3.5.0}"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT

validate() {
  kubeconform -strict -summary -kubernetes-version "$KUBE_VERSION" \
    -schema-location default -schema-location "$CRD_SCHEMAS" "$@"
}

chart=charts/nexiq
digest="sha256:$(printf '0%.0s' {1..64})"
for env in dev staging production; do
  echo "== $env"
  args=(-f environments/common.yaml -f "environments/$env.yaml" --set "image.digest=$digest")
  helm lint --strict "$chart" "${args[@]}"
  helm template nexiq "$chart" -n nexiq "${args[@]}" >"$out/$env.yaml"
  validate "$out/$env.yaml"
done
for values in "$chart"/ci/*-values.yaml; do
  echo "== $values"
  helm lint --strict "$chart" -f "$values"
  helm template nexiq "$chart" -n nexiq -f "$values" >"$out/$(basename "$values")"
  validate "$out/$(basename "$values")"
done

echo "== mistakes are rejected"
if helm template nexiq "$chart" -f "$chart/ci/kind-values.yaml" --set api.replica=2 >/dev/null 2>&1; then
  echo "the schema accepted an unknown key" >&2
  exit 1
fi
if helm template nexiq "$chart" --set secrets.existingSecret= >/dev/null 2>&1; then
  echo "the chart rendered without database credentials" >&2
  exit 1
fi

echo "== cluster platform chart"
platform=(--set domain=nexiq-dev.app --set acmeEmail=ops@example.com
  --set dns01.route53.region=us-east-1 --set secretStore.aws.service=SecretsManager
  --set secretStore.aws.region=us-east-1 --set devDatabase.enabled=true)
helm lint --strict cluster/platform "${platform[@]}"
helm template platform cluster/platform -n edge "${platform[@]}" >"$out/platform.yaml"
validate "$out/platform.yaml"

echo "== alert rules"
# The PrometheusRule's spec is a Prometheus rule file.
yq 'select(.kind == "PrometheusRule") | .spec' "$out/full-values.yaml" >"$out/rules.yaml"
[[ -s "$out/rules.yaml" ]] || { echo "no PrometheusRule rendered" >&2; exit 1; }
# Unit tests for the SLO alerts sit beside the chart and name rules.yaml.
cp "$chart"/rules-tests/*.test.yaml "$out/"
if [[ -n "${PROMTOOL:-}" ]]; then
  "$PROMTOOL" check rules "$out/rules.yaml"
  (cd "$out" && "$PROMTOOL" test rules ./*.test.yaml)
else
  chmod a+rx "$out" && chmod a+r "$out"/*.yaml # promtool runs as nobody
  docker run --rm -v "$out:/rules:ro" --entrypoint promtool "$PROMETHEUS_IMAGE" check rules /rules/rules.yaml
  docker run --rm -v "$out:/rules:ro" -w /rules --entrypoint sh "$PROMETHEUS_IMAGE" -c 'promtool test rules ./*.test.yaml'
fi
echo "chart checks passed"

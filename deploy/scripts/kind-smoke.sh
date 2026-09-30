#!/usr/bin/env bash
# Install the chart into a throwaway kind cluster with an image built from this
# checkout, then prove the release lifecycle:
#   1. install: the migrate hook creates the schema, every pod becomes ready
#      under the restricted Pod Security Standard and the network policies,
#      and `helm test` passes;
#   2. upgrade: the hook runs again on a current schema (a no-op), every pod
#      rolls, and `helm test` passes again;
#   3. a broken migration aborts the upgrade and leaves the release running.
#
# Needs docker, kind, kubectl and helm. IMAGE must already be built.
set -euo pipefail
cd "$(dirname "$0")/.."

IMAGE="${IMAGE:-nexiq-cloud:ci}"
CLUSTER="${CLUSTER:-nexiq-ci}"
NODE_IMAGE="${NODE_IMAGE:-}"
POSTGRES_IMAGE="${POSTGRES_IMAGE:-postgres:16-alpine}"
NS=nexiq
chart=charts/nexiq
values=(-f "$chart/ci/kind-values.yaml" --set "image.repository=${IMAGE%%:*}" --set "image.tag=${IMAGE##*:}")

diagnose() {
  echo "::group::cluster state"
  kubectl get all,jobs,networkpolicies -A -o wide || true
  kubectl -n "$NS" describe pods || true
  for p in $(kubectl -n "$NS" get pods -o name 2>/dev/null); do
    echo "--- $p"
    kubectl -n "$NS" logs "$p" --all-containers --tail=100 || true
  done
  kubectl get events -A --sort-by=.lastTimestamp | tail -50 || true
  echo "::endgroup::"
}
trap 'diagnose' ERR

if ! kind get clusters | grep -x "$CLUSTER" >/dev/null; then
  kind create cluster --name "$CLUSTER" --wait 180s ${NODE_IMAGE:+--image "$NODE_IMAGE"}
fi
kubectl config use-context "kind-$CLUSTER"
kind load docker-image "$IMAGE" --name "$CLUSTER"

# The database lives outside the app namespace, which enforces the restricted
# Pod Security Standard (the official postgres image does not meet it).
kubectl create namespace ci-db --dry-run=client -o yaml | kubectl apply -f -
sed "s|image: postgres:16-alpine|image: $POSTGRES_IMAGE|" "$chart/ci/postgres.yaml" | kubectl -n ci-db apply -f -
kubectl -n ci-db rollout status deploy/postgres --timeout=180s

kubectl create namespace "$NS" --dry-run=client -o yaml | kubectl apply -f -
kubectl label namespace "$NS" --overwrite \
  pod-security.kubernetes.io/enforce=restricted pod-security.kubernetes.io/enforce-version=latest
# Nothing sends mail during the smoke test; the URL only has to be valid.
data_key="$(head -c 32 /dev/urandom | base64)"
kubectl -n "$NS" create secret generic nexiq-env --dry-run=client -o yaml \
  --from-literal=NEXIQ_DATABASE_URL='postgres://nexiq:nexiq@postgres.ci-db:5432/nexiq?sslmode=disable' \
  --from-literal=NEXIQ_SMTP_URL='smtp://mail.invalid:1025' \
  --from-literal=NEXIQ_DATA_KEY="$data_key" |
  kubectl apply -f -

echo "== install"
helm upgrade --install nexiq "$chart" -n "$NS" "${values[@]}" --wait --timeout 10m
# grep reads the whole log: -q would stop at the first match, and kubectl,
# still writing, would die of SIGPIPE, which pipefail turns into a failure.
kubectl -n "$NS" logs job/nexiq-migrate | grep 'applied migration' >/dev/null
helm test nexiq -n "$NS" --logs --timeout 5m

echo "== upgrade: the hook runs again and every pod rolls"
before="$(kubectl -n "$NS" get pods -l app.kubernetes.io/component=api -o name)"
helm upgrade nexiq "$chart" -n "$NS" "${values[@]}" --set config.logLevel=debug --wait --timeout 10m
kubectl -n "$NS" logs job/nexiq-migrate | grep 'database schema is current' >/dev/null
after="$(kubectl -n "$NS" get pods -l app.kubernetes.io/component=api -o name)"
[[ "$before" != "$after" ]] || { echo "the config change did not roll the api pods" >&2; exit 1; }
helm test nexiq -n "$NS" --logs --timeout 5m

echo "== a failed migration aborts the upgrade"
kubectl -n "$NS" create secret generic nexiq-env-broken --dry-run=client -o yaml \
  --from-literal=NEXIQ_DATABASE_URL='postgres://nexiq:wrong@postgres.ci-db:5432/nexiq?sslmode=disable' \
  --from-literal=NEXIQ_SMTP_URL='smtp://mail.invalid:1025' \
  --from-literal=NEXIQ_DATA_KEY="$data_key" |
  kubectl apply -f -
revision="$(helm history nexiq -n "$NS" -o json | jq '[.[] | select(.status == "deployed")][0].revision')"
if helm upgrade nexiq "$chart" -n "$NS" "${values[@]}" --set secrets.existingSecret=nexiq-env-broken \
  --set migrate.backoffLimit=0 --set migrate.activeDeadlineSeconds=120 --wait --timeout 3m; then
  echo "an upgrade with a failing migration succeeded" >&2
  exit 1
fi
kubectl -n "$NS" get deploy -o jsonpath='{range .items[*]}{.metadata.name}={.spec.template.spec.containers[0].envFrom[1].secretRef.name}{"\n"}{end}' |
  grep -v '=nexiq-env$' && { echo "pods were rolled onto the broken release" >&2; exit 1; }
[[ "$(helm history nexiq -n "$NS" -o json | jq '[.[] | select(.status == "deployed")][0].revision')" == "$revision" ]]
helm test nexiq -n "$NS" --timeout 5m

trap - ERR
echo "kind smoke passed"

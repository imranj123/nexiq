#!/usr/bin/env bash
# Waits for free Ampere capacity in the staging cluster's availability domain,
# then nudges its node pool to fill and waits for the nodes to join. Free A1
# capacity comes and goes; OKE's own retries give up after a while.
#
# Usage: OCI_COMPARTMENT=<ocid> deploy/cluster/oci/wait-for-capacity.sh
#   CHECK_EVERY   seconds between checks (600)
set -euo pipefail
export SUPPRESS_LABEL_WARNING=True
C="${OCI_COMPARTMENT:?set OCI_COMPARTMENT to the compartment OCID}"
NAME="${OKE_NAME:-nexiq-staging}"
EVERY="${CHECK_EVERY:-600}"
KUBE="$HOME/.kube/$NAME"

AD=$(oci iam availability-domain list -c "$C" --query 'data[0].name' --raw-output)
CLUSTER=$(oci ce cluster list -c "$C" --name "$NAME" --lifecycle-state ACTIVE --query 'data[0].id' --raw-output)
POOL=$(oci ce node-pool list -c "$C" --cluster-id "$CLUSTER" --name arm --query 'data[0].id' --raw-output)
SIZE=$(oci ce node-pool get --node-pool-id "$POOL" --query 'data."node-config-details".size' --raw-output)

while :; do
  status=$(oci compute compute-capacity-report create --compartment-id "$C" --availability-domain "$AD" \
    --shape-availabilities '[{"instanceShape":"VM.Standard.A1.Flex","instanceShapeConfig":{"ocpus":1,"memoryInGBs":6}}]' \
    --query 'data."shape-availabilities"[0]."availability-status"' --raw-output 2>/dev/null || echo UNKNOWN)
  echo "$(date -u +%H:%M:%SZ) A1 capacity: $status"
  if [ "$status" = AVAILABLE ]; then
    # Re-sizing starts a fresh reconcile, with fresh retries.
    oci ce node-pool update --node-pool-id "$POOL" --size "$SIZE" --force >/dev/null
    for _ in $(seq 60); do
      ready=$(KUBECONFIG="$KUBE" kubectl get nodes --no-headers 2>/dev/null | grep -c " Ready " || true)
      echo "$(date -u +%H:%M:%SZ) nodes ready: $ready/$SIZE"
      [ "$ready" -ge "$SIZE" ] && { echo "all $SIZE nodes joined"; exit 0; }
      sleep 30
    done
  fi
  sleep "$EVERY"
done

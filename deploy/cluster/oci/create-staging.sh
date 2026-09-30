#!/usr/bin/env bash
# Creates the staging cluster on Oracle Cloud (OKE), inside the Always Free
# allowance: a Basic cluster (no control-plane charge), two Ampere A1 nodes of
# 1 OCPU / 6 GB (the whole free 2 OCPU / 12 GB), 50 GB boot volumes (of the
# free 200 GB), and free gateways. The load balancer is made later by the
# gateway's Service and must stay flexible at 10 Mbps (the free shape).
#
# Usage: deploy/cluster/oci/create-staging.sh
# Needs the OCI CLI configured (~/.oci/config), jq, and these, or defaults:
#   OCI_COMPARTMENT   the compartment's OCID (required)
#   OKE_VERSION       v1.36.1
#   OKE_NAME          nexiq-staging
#
# Safe to run again: each step reuses what already exists by name.
set -euo pipefail
export SUPPRESS_LABEL_WARNING=True

C="${OCI_COMPARTMENT:?set OCI_COMPARTMENT to the compartment OCID}"
VERSION="${OKE_VERSION:-v1.36.1}"
NAME="${OKE_NAME:-nexiq-staging}"
VCN_CIDR=10.20.0.0/16
API_CIDR=10.20.0.0/28
NODES_CIDR=10.20.10.0/24
LB_CIDR=10.20.20.0/24

q() { oci "$@" --raw-output; }
say() { printf '==> %s\n' "$*"; }
need() { [ -n "$2" ] || { echo "couldn't get $1; the OCI error is above" >&2; exit 1; }; }

AD=$(q iam availability-domain list -c "$C" --query 'data[0].name')
need "the availability domain" "$AD"

# ── Network ──────────────────────────────────────────────────────────────
VCN=$(q network vcn list -c "$C" --display-name "$NAME" --query 'data[0].id')
if [ -z "$VCN" ]; then
  say "VCN $VCN_CIDR"
  VCN=$(q network vcn create -c "$C" --display-name "$NAME" --cidr-blocks "[\"$VCN_CIDR\"]" \
    --dns-label nexiq --wait-for-state AVAILABLE --query 'data.id')
fi

IGW=$(q network internet-gateway list -c "$C" --vcn-id "$VCN" --query 'data[0].id')
[ -n "$IGW" ] || IGW=$(q network internet-gateway create -c "$C" --vcn-id "$VCN" --is-enabled true \
  --display-name "$NAME-igw" --wait-for-state AVAILABLE --query 'data.id')

NAT=$(q network nat-gateway list -c "$C" --vcn-id "$VCN" --query 'data[0].id')
[ -n "$NAT" ] || NAT=$(q network nat-gateway create -c "$C" --vcn-id "$VCN" \
  --display-name "$NAME-nat" --wait-for-state AVAILABLE --query 'data.id')

# The service gateway reaches OCI's own services (registry, object storage)
# without leaving Oracle's network.
SVC=$(q network service list --query "data[?contains(name, 'All') && contains(name, 'Services')] | [0].id")
SVC_CIDR=$(q network service list --query "data[?contains(name, 'All') && contains(name, 'Services')] | [0].\"cidr-block\"")
SGW=$(q network service-gateway list -c "$C" --vcn-id "$VCN" --query 'data[0].id')
[ -n "$SGW" ] || SGW=$(q network service-gateway create -c "$C" --vcn-id "$VCN" \
  --services "[{\"serviceId\":\"$SVC\"}]" --display-name "$NAME-sgw" --wait-for-state AVAILABLE --query 'data.id')

route_table() { # name rules-json
  local id
  id=$(q network route-table list -c "$C" --vcn-id "$VCN" --display-name "$1" --query 'data[0].id')
  [ -n "$id" ] || id=$(q network route-table create -c "$C" --vcn-id "$VCN" --display-name "$1" \
    --route-rules "$2" --wait-for-state AVAILABLE --query 'data.id')
  echo "$id"
}
RT_PUBLIC=$(route_table "$NAME-public" "[{\"destination\":\"0.0.0.0/0\",\"networkEntityId\":\"$IGW\"}]")
need "the VCN, gateways" "$VCN$IGW$NAT$SGW"
RT_PRIVATE=$(route_table "$NAME-private" "[
  {\"destination\":\"0.0.0.0/0\",\"networkEntityId\":\"$NAT\"},
  {\"destination\":\"$SVC_CIDR\",\"destinationType\":\"SERVICE_CIDR_BLOCK\",\"networkEntityId\":\"$SGW\"}]")

security_list() { # name ingress-json
  local id
  id=$(q network security-list list -c "$C" --vcn-id "$VCN" --display-name "$1" --query 'data[0].id')
  [ -n "$id" ] || id=$(q network security-list create -c "$C" --vcn-id "$VCN" --display-name "$1" \
    --egress-security-rules '[{"destination":"0.0.0.0/0","protocol":"all"}]' \
    --ingress-security-rules "$2" --wait-for-state AVAILABLE --query 'data.id')
  echo "$id"
}
tcp() { printf '{"source":"%s","protocol":"6","tcpOptions":{"destinationPortRange":{"min":%s,"max":%s}}}' "$1" "$2" "${3:-$2}"; }
# Path MTU discovery: ICMP "fragmentation needed", from anywhere.
PMTU='{"source":"0.0.0.0/0","protocol":"1","icmpOptions":{"type":3,"code":4}}'
VCN_ALL="{\"source\":\"$VCN_CIDR\",\"protocol\":\"all\"}"

# The API endpoint: kubectl and CI from anywhere (auth is the token), the
# nodes on 12250.
SL_API=$(security_list "$NAME-api" "[$(tcp 0.0.0.0/0 6443),$(tcp "$VCN_CIDR" 12250),$PMTU]")
# Nodes: anything inside the VCN (pods, the API, the load balancer), nothing from outside.
SL_NODES=$(security_list "$NAME-nodes" "[$VCN_ALL,$PMTU]")
# Load balancers: the web.
SL_LB=$(security_list "$NAME-lb" "[$(tcp 0.0.0.0/0 80),$(tcp 0.0.0.0/0 443),$PMTU]")
need "the route tables" "$RT_PUBLIC" && need "the private route table" "$RT_PRIVATE"
need "the security lists" "$SL_API" && need "the nodes' security list" "$SL_NODES" && need "the load balancers' security list" "$SL_LB"

subnet() { # name cidr route-table security-list private dns
  local id
  id=$(q network subnet list -c "$C" --vcn-id "$VCN" --display-name "$1" --query 'data[0].id')
  [ -n "$id" ] || id=$(q network subnet create -c "$C" --vcn-id "$VCN" --display-name "$1" --cidr-block "$2" \
    --route-table-id "$3" --security-list-ids "[\"$4\"]" --prohibit-public-ip-on-vnic "$5" \
    --dns-label "$6" --wait-for-state AVAILABLE --query 'data.id')
  echo "$id"
}
say "subnets"
SUB_API=$(subnet "$NAME-api" "$API_CIDR" "$RT_PUBLIC" "$SL_API" false api)
SUB_NODES=$(subnet "$NAME-nodes" "$NODES_CIDR" "$RT_PRIVATE" "$SL_NODES" true nodes)
SUB_LB=$(subnet "$NAME-lb" "$LB_CIDR" "$RT_PUBLIC" "$SL_LB" false lb)
need "the API subnet" "$SUB_API" && need "the nodes' subnet" "$SUB_NODES" && need "the load balancers' subnet" "$SUB_LB"

# ── Cluster ──────────────────────────────────────────────────────────────
CLUSTER=$(q ce cluster list -c "$C" --name "$NAME" --lifecycle-state ACTIVE --query 'data[0].id')
if [ -z "$CLUSTER" ]; then
  say "cluster $NAME ($VERSION, basic): about 10 minutes"
  oci ce cluster create -c "$C" --name "$NAME" --kubernetes-version "$VERSION" --vcn-id "$VCN" \
    --type BASIC_CLUSTER --endpoint-subnet-id "$SUB_API" --endpoint-public-ip-enabled true \
    --service-lb-subnet-ids "[\"$SUB_LB\"]" \
    --cluster-pod-network-options '[{"cniType":"FLANNEL_OVERLAY"}]' \
    --wait-for-state SUCCEEDED --wait-for-state FAILED --max-wait-seconds 1800 \
    --query 'data.status' --raw-output | tail -1 | grep -qx SUCCEEDED \
    || { echo "creating the cluster failed; see its work request in the console" >&2; exit 1; }
  CLUSTER=$(q ce cluster list -c "$C" --name "$NAME" --lifecycle-state ACTIVE --query 'data[0].id')
  [ -n "$CLUSTER" ] || { echo "the cluster didn't become active; see the console's work requests" >&2; exit 1; }
fi

# The newest Oracle Linux 8 ARM image built for this Kubernetes version.
IMAGE=$(oci ce node-pool-options get --node-pool-option-id "$CLUSTER" --raw-output \
  --query "data.sources[?contains(\"source-name\", 'aarch64') && contains(\"source-name\", 'Oracle-Linux-8') && contains(\"source-name\", 'OKE-${VERSION#v}') && !contains(\"source-name\", 'GPU')] | sort_by(@, &\"source-name\") | [-1].\"image-id\"")
[ -n "$IMAGE" ] || { echo "no ARM node image for $VERSION" >&2; exit 1; }

POOL=$(q ce node-pool list -c "$C" --cluster-id "$CLUSTER" --name arm --query 'data[0].id')
if [ -z "$POOL" ]; then
  say "node pool: 2 x VM.Standard.A1.Flex (1 OCPU, 6 GB)"
  oci ce node-pool create -c "$C" --cluster-id "$CLUSTER" --name arm --kubernetes-version "$VERSION" \
    --node-shape VM.Standard.A1.Flex --node-shape-config '{"ocpus":1,"memoryInGBs":6}' \
    --node-source-details "{\"sourceType\":\"IMAGE\",\"imageId\":\"$IMAGE\",\"bootVolumeSizeInGBs\":50}" \
    --size 2 --placement-configs "[{\"availabilityDomain\":\"$AD\",\"subnetId\":\"$SUB_NODES\"}]" \
    --wait-for-state SUCCEEDED --wait-for-state FAILED --max-wait-seconds 1800 \
    --query 'data.status' --raw-output | tail -1 | grep -qx SUCCEEDED || {
    # Usually OUT_OF_HOST_CAPACITY for free Ampere servers. The pool stays and
    # keeps reconciling; wait-for-capacity.sh reports when it can fill.
    echo "the node pool has no nodes yet. Free Ampere capacity in $AD:" >&2
    oci compute compute-capacity-report create --compartment-id "$C" --availability-domain "$AD" \
      --shape-availabilities '[{"instanceShape":"VM.Standard.A1.Flex","instanceShapeConfig":{"ocpus":1,"memoryInGBs":6}}]' \
      --query 'data."shape-availabilities"[0]."availability-status"' --raw-output >&2 || true
    exit 1
  }
fi

# Its own file, so the kubeconfig you already have is never touched:
#   export KUBECONFIG=$HOME/.kube/nexiq-staging
KUBE="$HOME/.kube/$NAME"
say "kubeconfig: $KUBE"
mkdir -p "$HOME/.kube"
oci ce cluster create-kubeconfig --cluster-id "$CLUSTER" --file "$KUBE" \
  --region "$(q iam region-subscription list --query 'data[?"is-home-region"] | [0]."region-name"')" \
  --token-version 2.0.0 --kube-endpoint PUBLIC_ENDPOINT --overwrite >/dev/null
chmod 600 "$KUBE"
KUBECONFIG="$KUBE" kubectl get nodes -o wide

#!/usr/bin/env bash
# Point kubectl and helm at an environment's cluster from a GitHub Actions job,
# using the job's OIDC token: no long-lived cloud credential is stored in
# GitHub. The cloud's trust policy decides which workflow, ref and
# environment may assume the deploy identity (deploy/README.md).
#
# CLUSTER: JSON from the repository variable <ENV>_CLUSTER, one of
#   {"provider":"eks","name":"…","region":"…","role_arn":"arn:aws:iam::…:role/…"}
#   {"provider":"gke","name":"…","location":"…","project":"…",
#    "workload_identity_provider":"projects/…/providers/…","service_account":"…@….iam.gserviceaccount.com"}
#   {"provider":"aks","name":"…","resource_group":"…","client_id":"…","tenant_id":"…","subscription_id":"…"}
#   {"provider":"kubeconfig"}   KUBECONFIG_DATA holds the file (dev and staging only)
# DEPLOY_ENV: dev, staging or production.
set -euo pipefail
: "${CLUSTER:?CLUSTER (the <ENV>_CLUSTER variable) is not set}"
: "${DEPLOY_ENV:?DEPLOY_ENV is not set}"

field() { jq -er --arg k "$1" '.[$k]' <<<"$CLUSTER"; }

# The job's OIDC token for an audience (needs `permissions: id-token: write`).
oidc_token() {
  : "${ACTIONS_ID_TOKEN_REQUEST_URL:?the job needs permissions: id-token: write}"
  curl -fsS -H "Authorization: bearer ${ACTIONS_ID_TOKEN_REQUEST_TOKEN}" \
    "${ACTIONS_ID_TOKEN_REQUEST_URL}&audience=$1" | jq -er .value
}

export KUBECONFIG="${RUNNER_TEMP:-/tmp}/kubeconfig"
umask 077

provider="$(field provider)"
case "$provider" in
  eks)
    token_file="${RUNNER_TEMP:-/tmp}/aws-token"
    oidc_token sts.amazonaws.com >"$token_file"
    creds="$(aws sts assume-role-with-web-identity --role-arn "$(field role_arn)" \
      --role-session-name "github-${GITHUB_RUN_ID:-local}" --web-identity-token "file://$token_file" \
      --duration-seconds 3600 --output json)"
    {
      echo "AWS_ACCESS_KEY_ID=$(jq -r .Credentials.AccessKeyId <<<"$creds")"
      echo "AWS_SECRET_ACCESS_KEY=$(jq -r .Credentials.SecretAccessKey <<<"$creds")"
      echo "AWS_SESSION_TOKEN=$(jq -r .Credentials.SessionToken <<<"$creds")"
      echo "AWS_REGION=$(field region)"
    } >"${RUNNER_TEMP:-/tmp}/aws.env"
    # shellcheck source=/dev/null
    set -a && . "${RUNNER_TEMP:-/tmp}/aws.env" && set +a
    echo "::add-mask::$AWS_SECRET_ACCESS_KEY"
    echo "::add-mask::$AWS_SESSION_TOKEN"
    if [[ -n "${GITHUB_ENV:-}" ]]; then cat "${RUNNER_TEMP:-/tmp}/aws.env" >>"$GITHUB_ENV"; fi
    aws eks update-kubeconfig --name "$(field name)" --region "$(field region)"
    ;;
  gke)
    token_file="${RUNNER_TEMP:-/tmp}/gcp-token"
    audience="//iam.googleapis.com/$(field workload_identity_provider)"
    oidc_token "$audience" >"$token_file"
    cred="${RUNNER_TEMP:-/tmp}/gcp-cred.json"
    jq -n --arg aud "$audience" --arg file "$token_file" --arg sa "$(field service_account)" '{
      type: "external_account", audience: $aud,
      subject_token_type: "urn:ietf:params:oauth:token-type:jwt",
      token_url: "https://sts.googleapis.com/v1/token",
      service_account_impersonation_url: "https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/\($sa):generateAccessToken",
      credential_source: {file: $file}}' >"$cred"
    gcloud auth login --cred-file="$cred" --quiet
    export USE_GKE_GCLOUD_AUTH_PLUGIN=True
    gcloud container clusters get-credentials "$(field name)" \
      --location "$(field location)" --project "$(field project)"
    if [[ -n "${GITHUB_ENV:-}" ]]; then echo "CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE=$cred" >>"$GITHUB_ENV"; fi
    ;;
  aks)
    az login --service-principal --username "$(field client_id)" --tenant "$(field tenant_id)" \
      --federated-token "$(oidc_token api://AzureADTokenExchange)" --output none
    az account set --subscription "$(field subscription_id)"
    az aks get-credentials --name "$(field name)" --resource-group "$(field resource_group)" --file "$KUBECONFIG"
    kubelogin convert-kubeconfig -l azurecli
    ;;
  kubeconfig)
    if [[ "$DEPLOY_ENV" == production ]]; then
      echo "::error::production is reached through OIDC only; a stored kubeconfig is refused" >&2
      exit 1
    fi
    : "${KUBECONFIG_DATA:?the <ENV>_KUBECONFIG secret is empty}"
    printf '%s\n' "$KUBECONFIG_DATA" >"$KUBECONFIG"
    ;;
  *)
    echo "::error::unknown cluster provider '$provider'" >&2
    exit 1
    ;;
esac

if [[ -n "${GITHUB_ENV:-}" ]]; then echo "KUBECONFIG=$KUBECONFIG" >>"$GITHUB_ENV"; fi
kubectl version --output=yaml >/dev/null
echo "connected to the $DEPLOY_ENV cluster ($provider)"

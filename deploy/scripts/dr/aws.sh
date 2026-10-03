#!/usr/bin/env bash
# Point-in-time restore of an RDS for PostgreSQL instance, for the restore
# drill (dr-drill.yml). Uses the caller's AWS identity; it needs only
# rds:RestoreDBInstanceToPointInTime, rds:DescribeDBInstances,
# rds:AddTagsToResource and rds:DeleteDBInstance.
#
#   aws.sh restore   prints the restored instance's address
#   aws.sh delete
#
# DR_SOURCE           the production instance's identifier
# DR_TARGET           the copy's identifier (deleted afterwards)
# DR_TARGET_TIME      RFC 3339, the moment to restore to
# DR_SUBNET_GROUP     a DB subnet group the drill runner can reach
# DR_SECURITY_GROUPS  comma-separated security group ids
set -euo pipefail
: "${DR_TARGET:?}"

case "${1:-}" in
  restore)
    : "${DR_SOURCE:?}" "${DR_TARGET_TIME:?}" "${DR_SUBNET_GROUP:?}" "${DR_SECURITY_GROUPS:?}"
    IFS=, read -r -a groups <<<"$DR_SECURITY_GROUPS"
    aws rds restore-db-instance-to-point-in-time \
      --source-db-instance-identifier "$DR_SOURCE" \
      --target-db-instance-identifier "$DR_TARGET" \
      --restore-time "$DR_TARGET_TIME" \
      --db-subnet-group-name "$DR_SUBNET_GROUP" \
      --vpc-security-group-ids "${groups[@]}" \
      --no-publicly-accessible --no-multi-az \
      --tags Key=nexiq-dr-drill,Value=true >/dev/null
    # `aws rds wait` gives up after 30 minutes; a large restore takes longer.
    for _ in $(seq 1 120); do
      status="$(aws rds describe-db-instances --db-instance-identifier "$DR_TARGET" \
        --query 'DBInstances[0].DBInstanceStatus' --output text)"
      [[ "$status" == available ]] && break
      sleep 30
    done
    [[ "$status" == available ]] || { echo "the copy is still $status after an hour" >&2; exit 1; }
    aws rds describe-db-instances --db-instance-identifier "$DR_TARGET" \
      --query 'DBInstances[0].Endpoint.Address' --output text
    ;;
  delete)
    aws rds delete-db-instance --db-instance-identifier "$DR_TARGET" \
      --skip-final-snapshot --delete-automated-backups >/dev/null
    ;;
  *)
    echo "usage: $0 restore|delete" >&2
    exit 2
    ;;
esac

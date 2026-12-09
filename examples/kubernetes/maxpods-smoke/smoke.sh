#!/usr/bin/env bash
# Smoke test for Terraform digitalocean_kubernetes_cluster.max_pods_per_node
# using a local dev_overrides build of the provider.
#
# Usage:
#   DIGITALOCEAN_TOKEN=$(doctl auth token) bash ./examples/kubernetes/maxpods-smoke/smoke.sh
#   MODE=apply DIGITALOCEAN_TOKEN=$(doctl auth token) bash ./examples/kubernetes/maxpods-smoke/smoke.sh

set -euo pipefail

MODE="${MODE:-safe}"
REGION="${REGION:-sgp1}"
VERSION="${VERSION:-1.36.5-do.3}"

if [[ -z "${DIGITALOCEAN_TOKEN:-}" ]]; then
  echo "Set DIGITALOCEAN_TOKEN (e.g. export DIGITALOCEAN_TOKEN=\$(doctl auth token))" >&2
  exit 1
fi

TMPDIR_WORK="$(mktemp -d -t tf-maxpods-smoke.XXXXXX)"
trap 'rm -rf "$TMPDIR_WORK"' EXIT

echo "Building local terraform-provider-digitalocean..."
go build -o "$TMPDIR_WORK/terraform-provider-digitalocean" .

cat > "$TMPDIR_WORK/dev.tfrc" <<EOF
provider_installation {
  dev_overrides {
    "digitalocean/digitalocean" = "$TMPDIR_WORK"
  }
  direct {}
}
EOF

cp examples/kubernetes/maxpods-smoke/main.tf "$TMPDIR_WORK/main.tf"
export TF_CLI_CONFIG_FILE="$TMPDIR_WORK/dev.tfrc"

cd "$TMPDIR_WORK"

echo ""
echo "=== 1. Plan with max_pods_per_node=0 (expect plan-time validation error) ==="
terraform plan -var="region=$REGION" -var="k8s_version=$VERSION" -var="max_pods_per_node=0" || true

echo ""
echo "=== 2. Plan with max_pods_per_node=200 (expect plan-time validation error) ==="
terraform plan -var="region=$REGION" -var="k8s_version=$VERSION" -var="max_pods_per_node=200" || true

echo ""
echo "=== 3. Plan with max_pods_per_node omitted (expect known after apply) ==="
terraform plan -var="region=$REGION" -var="k8s_version=$VERSION"

echo ""
echo "=== 4. Plan with max_pods_per_node=220 (expect clean plan) ==="
terraform plan -var="region=$REGION" -var="k8s_version=$VERSION" -var="max_pods_per_node=220"

if [[ "$MODE" != "apply" ]]; then
  echo ""
  echo "Done (safe mode). Set MODE=apply to also apply & destroy a 220-pod cluster."
  exit 0
fi

echo ""
echo "=== 5. Apply with max_pods_per_node=220, verify outputs, then destroy ==="
terraform apply -auto-approve -var="region=$REGION" -var="k8s_version=$VERSION" -var="max_pods_per_node=220"
terraform output
terraform destroy -auto-approve -var="region=$REGION" -var="k8s_version=$VERSION" -var="max_pods_per_node=220"

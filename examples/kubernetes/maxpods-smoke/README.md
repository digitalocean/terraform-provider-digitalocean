# Terraform `max_pods_per_node` smoke test

Builds `terraform-provider-digitalocean` locally, configures `dev_overrides` in
a temporary `TF_CLI_CONFIG_FILE`, and runs `terraform plan` (and optionally
`apply` + `destroy`) against the live DOKS API.

## Run

```sh
export DIGITALOCEAN_TOKEN=$(doctl auth token)

# Safe mode (default): plan-time validation + clean plans. Creates nothing.
bash ./examples/kubernetes/maxpods-smoke/smoke.sh

# Apply mode: also creates a 220-pod cluster, checks resource + data source outputs, then destroys it.
MODE=apply bash ./examples/kubernetes/maxpods-smoke/smoke.sh
```

Optional env vars: `REGION` (default `sgp1`), `VERSION` (default `1.36.5-do.3`).

## Cases

| # | Action | Expected |
|---|--------|----------|
| 1 | `plan` with `max_pods_per_node = 0` | Plan-time validation error (`expected max_pods_per_node to be one of [110 220 450]`) |
| 2 | `plan` with `max_pods_per_node = 200` | Plan-time validation error |
| 3 | `plan` with `max_pods_per_node` omitted | Clean plan, `(known after apply)` |
| 4 | `plan` with `max_pods_per_node = 220` | Clean plan showing `max_pods_per_node = 220` |
| 5 | `apply` + `destroy` with `max_pods_per_node = 220` (`MODE=apply`) | Both resource and data source outputs show `220`, then cluster is destroyed |

---
page_title: "DigitalOcean: digitalocean_ads_data_flows"
subcategory: "Agent Data Services"
---

# digitalocean_ads_data_flows

Get information on the Agent Data Services (ADS) data flows in a workspace,
with the ability to filter and sort the results.

-> **Note:** Agent Data Services is in private preview and available only to
invited teams.

## Example Usage

Get the paused data flows in a workspace:

```hcl
data "digitalocean_ads_data_flows" "paused" {
  region       = "mem1"
  workspace_id = digitalocean_ads_workspace.analytics.id

  filter {
    key    = "state"
    values = ["paused"]
  }
}

output "names" {
  value = data.digitalocean_ads_data_flows.paused.data_flows[*].name
}
```

## Argument Reference

* `region` - (Required) The slug of the workspace's region.
* `workspace_id` - (Required) The UUID of the workspace to list data flows in.
* `filter` - (Optional) Filter the results.
  The `filter` block is documented below.
* `sort` - (Optional) Sort the results.
  The `sort` block is documented below.

`filter` supports the following arguments:

* `key` - (Required) Filter the data flows by this key. This may be one of
  `id`, `name`, `image_ref`, `desired_replicas`, `max_replicas`, `state`,
  `desired_state`, `spec`, `tarball_requested`, `tarball_attached`,
  `last_error`, `created_at`, or `updated_at`.
* `values` - (Required) A list of values to match against the `key` field. Only
  retrieves data flows where the `key` field takes on one or more of the values
  provided here.
* `match_by` - (Optional) One of `exact` (default), `re`, or `substring`. For
  string-typed fields, specify `re` to match by using the `values` as regular
  expressions, or specify `substring` to match by treating the `values` as
  substrings to find within the string field.
* `all` - (Optional) Set to `true` to require that a field match all of the
  `values` instead of just one or more of them.

`sort` supports the following arguments:

* `key` - (Required) Sort the data flows by this key. This may be any of the
  keys accepted by `filter`.
* `direction` - (Required) The sort direction. This may be either `asc` or `desc`.

## Attributes Reference

* `data_flows` - A list of data flows satisfying any `filter` and `sort`
  criteria. Each data flow has the following attributes:
  - `id` - The UUID of the data flow.
  - `name` - The name of the data flow.
  - `image_ref` - The container image the data flow runs.
  - `desired_replicas` - The number of replicas; `0` while paused.
  - `max_replicas` - The upper bound on replicas.
  - `state` - The lifecycle state: `pending`, `provisioning`, `active`,
    `paused`, `failed`, or `deleting`.
  - `desired_state` - The target of the last lifecycle operation.
  - `spec` - The launch document stored by the API, as JSON.
  - `tarball_requested` - The digest of the tarball the manifest names.
  - `tarball_attached` - The digest of the tarball bound to the data flow.
  - `last_error` - Why the last operation stopped, if it did.
  - `created_at` - When the data flow was created.
  - `updated_at` - When the data flow was last updated.

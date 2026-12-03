---
page_title: "DigitalOcean: digitalocean_ads_workspaces"
subcategory: "Agent Data Services"
---

# digitalocean_ads_workspaces

Get information on the Agent Data Services (ADS) workspaces in a region, with
the ability to filter and sort the results.

Note: Query credentials are not included. Use the
[`digitalocean_ads_workspace`](ads_workspace) data source to read the
credentials of a single workspace.

-> **Note:** Agent Data Services is in private preview and available only to
invited teams.

## Example Usage

Get all active workspaces in a region, sorted by name:

```hcl
data "digitalocean_ads_workspaces" "active" {
  region = "mem1"

  filter {
    key    = "status"
    values = ["active"]
  }

  sort {
    key       = "name"
    direction = "asc"
  }
}

output "names" {
  value = data.digitalocean_ads_workspaces.active.workspaces[*].name
}
```

## Argument Reference

* `region` - (Required) The slug of the region to list workspaces in. `mem1`
  (Memphis) is currently the only supported region.
* `filter` - (Optional) Filter the results.
  The `filter` block is documented below.
* `sort` - (Optional) Sort the results.
  The `sort` block is documented below.

`filter` supports the following arguments:

* `key` - (Required) Filter the workspaces by this key. This may be one of
  `id`, `name`, `region`, `query_instance_size`, `status`, `query_endpoint`,
  or `owner_uuid`.
* `values` - (Required) A list of values to match against the `key` field. Only
  retrieves workspaces where the `key` field takes on one or more of the values
  provided here.
* `match_by` - (Optional) One of `exact` (default), `re`, or `substring`. For
  string-typed fields, specify `re` to match by using the `values` as regular
  expressions, or specify `substring` to match by treating the `values` as
  substrings to find within the string field.
* `all` - (Optional) Set to `true` to require that a field match all of the
  `values` instead of just one or more of them.

`sort` supports the following arguments:

* `key` - (Required) Sort the workspaces by this key. This may be one of `id`,
  `name`, `region`, `query_instance_size`, `status`, `query_endpoint`, or
  `owner_uuid`.
* `direction` - (Required) The sort direction. This may be either `asc` or `desc`.

## Attributes Reference

* `workspaces` - A list of workspaces satisfying any `filter` and `sort`
  criteria. Each workspace has the following attributes:
  - `id` - The UUID of the workspace.
  - `region` - The slug of the region the workspace is in.
  - `name` - The name of the workspace.
  - `query_instance_size` - The size of the query engine.
  - `status` - The lifecycle status of the workspace.
  - `query_endpoint` - The hostname for querying the workspace.
  - `owner_uuid` - The UUID of the team that owns the workspace.

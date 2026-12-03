---
page_title: "DigitalOcean: digitalocean_ads_workspace"
subcategory: "Agent Data Services"
---

# digitalocean_ads_workspace

Get information about an Agent Data Services (ADS) workspace, including the
credentials for its query endpoint.

-> **Note:** Agent Data Services is in private preview and available only to
invited teams.

## Example Usage

Look up a workspace by name and pass its query connection details to an app:

```hcl
data "digitalocean_ads_workspace" "analytics" {
  region = "mem1"
  name   = "analytics"
}

output "query_endpoint" {
  value = data.digitalocean_ads_workspace.analytics.query_endpoint
}

output "query_password" {
  value     = data.digitalocean_ads_workspace.analytics.query_password
  sensitive = true
}
```

Look up a workspace by UUID:

```hcl
data "digitalocean_ads_workspace" "analytics" {
  region = "mem1"
  id     = "6a8f3c2e-1b4d-4e7a-9c5f-2d8e1a3b7c90"
}
```

## Argument Reference

* `region` - (Required) The slug of the region the workspace is in. `mem1`
  (Memphis) is currently the only supported region.
* `id` - (Optional) The UUID of the workspace.
* `name` - (Optional) The name of the workspace.

Exactly one of `id` or `name` must be set.

## Attributes Reference

* `name` - The name of the workspace.
* `query_instance_size` - The size of the query engine.
* `status` - The lifecycle status of the workspace, such as `provisioning`,
  `active`, or `errored`.
* `query_endpoint` - The hostname for querying the workspace.
* `owner_uuid` - The UUID of the team that owns the workspace.
* `query_user` - The user name for the query endpoint.
* `query_password` - The password for the query endpoint. This attribute is
  sensitive.

`query_user` and `query_password` are only set while the workspace is
`active`; they are empty while it is provisioning or errored.

~> **Note:** `query_password` is hidden in plan output but stored in plain text
in the Terraform state. Protect your state accordingly.

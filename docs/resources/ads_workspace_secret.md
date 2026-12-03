---
page_title: "DigitalOcean: digitalocean_ads_workspace_secret"
subcategory: "Agent Data Services"
---

# digitalocean_ads_workspace_secret

Provides a DigitalOcean Agent Data Services (ADS) workspace secret resource. A
secret is a named set of string properties stored in a workspace, which data
flows reference by key.

-> **Note:** Agent Data Services is in private preview and available only to
invited teams.

The API never returns secret values. Terraform can detect when the property
names of a secret change outside Terraform, but not when only its values
change.

## Example Usage

Using `data`, which keeps the values in state:

```hcl
resource "digitalocean_ads_workspace" "analytics" {
  region = "mem1"
  name   = "analytics"
}

resource "digitalocean_ads_workspace_secret" "db" {
  region       = digitalocean_ads_workspace.analytics.region
  workspace_id = digitalocean_ads_workspace.analytics.id
  key          = "db-creds"
  data = {
    username = "admin"
    password = var.db_password
  }
}
```

Using `data_wo`, which keeps the values out of state (Terraform 1.11 or later):

```hcl
resource "digitalocean_ads_workspace_secret" "db" {
  region          = digitalocean_ads_workspace.analytics.region
  workspace_id    = digitalocean_ads_workspace.analytics.id
  key             = "db-creds"
  data_wo         = jsonencode({ username = "admin", password = var.db_password })
  data_wo_version = 1
}
```

## Argument Reference

The following arguments are supported:

* `region` - (Required) The slug of the workspace's region. Changing this
  forces a new secret.
* `workspace_id` - (Required) The UUID of the workspace that holds the secret.
  Changing this forces a new secret.
* `key` - (Required) The name of the secret. It must be a lowercase DNS
  subdomain name, such as `db-creds`. Changing this forces a new secret.
* `data` - (Optional) A map of property names to string values. The values are
  stored in state as sensitive. Exactly one of `data` or `data_wo` must be set.
* `data_wo` - (Optional) The properties as a JSON object of string values.
  This argument is write-only: it is never stored in state or plan, and
  requires Terraform 1.11 or later. Exactly one of `data` or `data_wo` must be
  set.
* `data_wo_version` - (Optional) A number that tracks `data_wo`. Terraform
  cannot see changes to a write-only value, so change this number to put new
  data. Required with `data_wo`.

## Attributes Reference

In addition to the above arguments, the following attributes are exported:

* `id` - The region, workspace UUID and key, separated by commas.
* `keys` - The property names stored in the secret, sorted.
* `version` - The current version of the secret. Each put creates a new
  version.
* `created_time` - When the current version was written.

## Import

A secret can be imported using its region, workspace UUID and key separated by
commas, e.g.

```
terraform import digitalocean_ads_workspace_secret.db mem1,6a8f3c2e-1b4d-4e7a-9c5f-2d8e1a3b7c90,db-creds
```

The API does not return secret values, so import does not populate `data`. The
next `terraform apply` puts the configured values as a new version.

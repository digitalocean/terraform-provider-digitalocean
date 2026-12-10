---
page_title: "DigitalOcean: digitalocean_ads_data_flow"
subcategory: "Agent Data Services"
---

# digitalocean_ads_data_flow

Provides a DigitalOcean Agent Data Services (ADS) data flow resource. A data
flow runs a function chain in a workspace, as described by a launch manifest.

-> **Note:** Agent Data Services is in private preview and available only to
invited teams.

## Example Usage

```hcl
resource "digitalocean_ads_workspace" "analytics" {
  region = "mem1"
  name   = "analytics"
}

resource "digitalocean_ads_data_flow" "orders" {
  region       = digitalocean_ads_workspace.analytics.region
  workspace_id = digitalocean_ads_workspace.analytics.id
  manifest     = file("${path.module}/orders.json")

  desired_replicas = 2
  max_replicas     = 4
}
```

## Function-chain tarballs

A data flow provisions only once the function-chain tarball named by its
manifest (`tarball.sha256`) has been uploaded. This provider does not upload
tarballs. Upload one with doctl or the API before applying.

* If the tarball is already uploaded, creation waits for the data flow to
  become `active`.
* If it is not, the data flow is created in the `pending` state and Terraform
  shows a warning. It starts provisioning after the tarball is uploaded and
  attached outside Terraform.
* If the manifest names no tarball, the data flow is created in the `pending`
  state.

Replica changes need an `active` data flow, so they fail while it is `pending`.

## Argument Reference

The following arguments are supported:

* `region` - (Required) The slug of the workspace's region. Changing this
  forces a new data flow.
* `workspace_id` - (Required) The UUID of the workspace to run the data flow
  in. Changing this forces a new data flow.
* `manifest` - (Required) The launch manifest, as a JSON object. Changes are
  sent as a [JSON merge patch](https://www.rfc-editor.org/rfc/rfc7386), so
  only the keys that changed are sent. The API rejects changes to keys it
  treats as immutable, and rejects any manifest change while the data flow is
  `provisioning`.
* `name` - (Optional) The name of the data flow, unique among the workspace's
  data flows. Defaults to the manifest's `name`; when both are set they must
  match. Changing this forces a new data flow.
* `image_ref` - (Optional) The container image to run. May be set in the
  manifest instead; when both are set they must match. Changing this forces a
  new data flow.
* `desired_replicas` - (Optional) The number of replicas to run. Defaults to
  1, and must be at least 1 on create.
  - Set it to `0` to pause the data flow; Terraform waits until it is `paused`.
  - Set it back to a positive number to resume; Terraform waits until it is
    `active`, then scales if needed.
* `max_replicas` - (Optional) The upper bound on replicas. When not set, it
  defaults to `desired_replicas` and is raised to match whenever
  `desired_replicas` goes above it. It cannot change while the data flow is
  paused.

## Attributes Reference

In addition to the above arguments, the following attributes are exported:

* `id` - The UUID of the data flow.
* `state` - The lifecycle state: `pending`, `provisioning`, `active`,
  `paused`, `failed`, or `deleting`.
* `desired_state` - The target of the last lifecycle operation: `running`,
  `paused`, `deleted`, or empty.
* `spec` - The launch document stored by the API, as JSON. It includes keys
  the API adds, so it differs from `manifest`.
* `tarball_requested` - The digest of the tarball the manifest names.
* `tarball_attached` - The digest of the tarball bound to the data flow.
* `last_error` - Why the last operation stopped, if it did.
* `created_at` - When the data flow was created.
* `updated_at` - When the data flow was last updated.

## Timeouts

`timeouts` block allows you to configure [operation timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts):

* `create` - (Default `30 minutes`) Used when waiting for the data flow to
  become `active`. Creation fails if the data flow reports `failed`.
* `update` - (Default `30 minutes`) Used when waiting for a pause or resume,
  and when retrying while another lifecycle operation is in progress.
* `delete` - (Default `30 minutes`) Used when waiting for the data flow to be
  torn down.

## Import

A data flow can be imported using its region, workspace UUID and UUID
separated by commas, e.g.

```
terraform import digitalocean_ads_data_flow.orders mem1,6a8f3c2e-1b4d-4e7a-9c5f-2d8e1a3b7c90,0b7c1d2e-3f4a-4b5c-8d6e-7f8091a2b3c4
```

The API does not return the manifest as it was sent, so import does not
populate `manifest`. The next `terraform apply` records the configured
manifest without sending it; later changes are sent as merge patches.

---
page_title: "DigitalOcean: digitalocean_ads_workspace"
subcategory: "Agent Data Services"
---

# digitalocean_ads_workspace

Provides a DigitalOcean Agent Data Services (ADS) workspace resource. A
workspace holds a team's data, data flows, and query endpoint in one region.

-> **Note:** Agent Data Services is in private preview and available only to
invited teams.

## Example Usage

```hcl
resource "digitalocean_ads_workspace" "analytics" {
  region              = "mem1"
  name                = "analytics"
  query_instance_size = "medium"
}
```

## Argument Reference

The API has no update call for workspaces, so changing any argument destroys
the workspace and creates a new one.

The following arguments are supported:

* `region` - (Required) The slug of the region to create the workspace in.
  `mem1` (Memphis) is currently the only supported region. See
  [Regional Availability](https://docs.digitalocean.com/platform/regional-availability/)
  for slug definitions. Changing this forces a new workspace.
* `name` - (Optional) The name of the workspace. It must be lowercase
  alphanumeric with interior hyphens, at most 40 characters, and unique within
  the team. The API picks a name when omitted. Changing this forces a new
  workspace.
* `query_instance_size` - (Optional) The size of the query engine: `small`,
  `medium`, `large`, `xl`, `2xl`, or `max`. Defaults to `small`. `xl`, `2xl`
  and `max` are available only to teams they are enabled for; other teams get
  an error from the API. Changing this forces a new workspace.

## Attributes Reference

In addition to the above arguments, the following attributes are exported:

* `id` - The UUID of the workspace.
* `status` - The lifecycle status of the workspace, such as `provisioning`,
  `active`, or `errored`.
* `query_endpoint` - The hostname for querying the workspace.
* `owner_uuid` - The UUID of the team that owns the workspace.

Query credentials are not exported by this resource. Use the
[`digitalocean_ads_workspace`](../data-sources/ads_workspace) data source to
read them.

## Timeouts

`timeouts` block allows you to configure [operation timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts):

* `create` - (Default `45 minutes`) Used when waiting for the workspace to
  become `active`. Creation fails immediately if the workspace reports
  `errored`.

Delete returns as soon as the API accepts the request. The workspace stops
being returned by the API right away and is torn down in the background.

## Import

A workspace can be imported using its region and UUID separated by a comma,
because every workspace API call is addressed by region, e.g.

```
terraform import digitalocean_ads_workspace.analytics mem1,6a8f3c2e-1b4d-4e7a-9c5f-2d8e1a3b7c90
```

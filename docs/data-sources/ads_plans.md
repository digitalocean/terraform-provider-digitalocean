---
page_title: "DigitalOcean: digitalocean_ads_plans"
subcategory: "Agent Data Services"
---

# digitalocean_ads_plans

Get the regions and query engine sizes your team can use when creating an
Agent Data Services (ADS) workspace.

-> **Note:** Agent Data Services is in private preview and available only to
invited teams.

## Example Usage

List the regions open for new workspaces:

```hcl
data "digitalocean_ads_plans" "all" {}

output "regions" {
  value = [
    for p in data.digitalocean_ads_plans.all.plans : p.region_slug
    if p.available_for_create
  ]
}
```

## Argument Reference

This data source has no arguments.

## Attributes Reference

* `plans` - A list of region offerings. Each plan has the following attributes:
  - `region_slug` - The slug of the region.
  - `available_for_create` - Whether the team can create workspaces in this
    region.
  - `query_engine_sizes` - The query engine sizes the team can choose in this
    region:
    - `size` - The value to pass as `query_instance_size` on
      [`digitalocean_ads_workspace`](../resources/ads_workspace).
    - `droplet_slug` - The Droplet size slug backing the query engine.
    - `cpu` - The number of vCPUs.
    - `memory_gi` - The amount of memory in GiB.

---
page_title: "DigitalOcean: digitalocean_insights_log_export_policy"
subcategory: "Monitoring"
---

# digitalocean_insights_log_export_policy

Provides a DigitalOcean Insights log export policy. A policy selects a team's
logs in one region and sends them to a log export destination.

## Example Usage

```hcl
resource "digitalocean_insights_log_export_destination" "example" {
  name     = "production-otlp"
  endpoint = "https://otlp.example.com/otlp"

  header {
    name   = "Authorization"
    value  = "Bearer ${var.otlp_token}"
    secret = true
  }
}

resource "digitalocean_insights_log_export_policy" "example" {
  name             = "nyc1-droplet-logs"
  destination_uuid = digitalocean_insights_log_export_destination.example.uuid
  region           = "nyc1"
  enabled          = true
  resource_urns    = ["do:droplet:${digitalocean_droplet.web.id}"]
}

resource "digitalocean_droplet" "web" {
  image  = "ubuntu-24-04-x64"
  name   = "web-1"
  region = "nyc1"
  size   = "s-1vcpu-1gb"
}
```

### Export all logs in a region

Omit `resource_urns` (or set it to an empty list) to select all logs of the team
in the region.

```hcl
resource "digitalocean_insights_log_export_policy" "all_nyc1" {
  name             = "nyc1-all-logs"
  destination_uuid = digitalocean_insights_log_export_destination.example.uuid
  region           = "nyc1"
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) The policy's display name. Must be unique within the team.
* `destination_uuid` - (Required) The UUID of the log export destination that receives the logs.
* `region` - (Required) The region whose logs are exported. Changing this forces a new resource.
* `enabled` - (Optional) Whether logs are exported by this policy. Defaults to `true`.
* `resource_urns` - (Optional) Resource URNs whose logs are exported (for example
  `do:droplet:12345`). Empty selects all logs of the team in the region. At most 100 URNs.

~> On update, `resource_urns` always replaces the stored list. Clearing it selects
all logs in the region.

## Attributes Reference

In addition to the arguments listed above, the following attributes are exported:

* `uuid` - The UUID of the policy.
* `id` - The ID of the policy (same as `uuid`).
* `created_at` - The time the policy was created.
* `updated_at` - The time the policy was last updated.

## Import

Log export policies can be imported using the policy `uuid`, e.g.

```shell
terraform import digitalocean_insights_log_export_policy.example 3f2504e0-4f89-41d3-9a0c-0305e82c3301
```

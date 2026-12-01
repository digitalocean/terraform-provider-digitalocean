---
page_title: "DigitalOcean: digitalocean_insights_log_export_destination"
subcategory: "Monitoring"
---

# digitalocean_insights_log_export_destination

Provides a DigitalOcean Insights log export destination. A destination is an
HTTPS OTLP/HTTP endpoint that receives exported logs.

-> **Note:** The exporter appends `/v1/logs` to the endpoint. Do not include
`/v1/logs` in the URL, and do not put credentials in the URL — use `header`
blocks instead.

## Example Usage

```hcl
resource "digitalocean_insights_log_export_destination" "example" {
  name     = "production-otlp"
  endpoint = "https://otlp.example.com/otlp"
  enabled  = true

  header {
    name   = "Authorization"
    value  = "Bearer ${var.otlp_token}"
    secret = true
  }

  header {
    name  = "X-Scope-OrgID"
    value = "tenant-1"
  }
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) The destination's display name. Must be unique within the team.
* `endpoint` - (Required) The HTTPS OTLP/HTTP base URL. Credentials must not appear in the URL.
* `enabled` - (Optional) Whether logs are sent to this destination. Defaults to `true`.
* `header` - (Optional) One or more headers sent with each export request. At most 20 headers.
  * `name` - (Required) The header name (for example `Authorization` or `X-Scope-OrgID`).
  * `value` - (Optional) The header value. **Sensitive.** Required on create for secret headers.
    On update, an empty value for an existing secret keeps the stored credential.
  * `secret` - (Optional) When `true`, the value is a credential and is never returned by the API.
    Defaults to `false`.

~> On update, the provider always sends the full header list. Omitting headers that
previously existed removes them, including secrets. Existing secret headers keep
their stored value unless you change `value` in configuration.

## Attributes Reference

In addition to the arguments listed above, the following attributes are exported:

* `uuid` - The UUID of the destination.
* `id` - The ID of the destination (same as `uuid`).
* `secret_configured` - Nested under each `header`; `true` when a secret value is stored.
* `status` - Delivery status of the destination.
  * `delivery_status` - Overall delivery status across regions.
  * `region` - Per-region status entries with `region`, `delivery_status`,
    and optional error fields (`error_code`, `error_http_status`, `error_message`).
* `created_at` - The time the destination was created.
* `updated_at` - The time the destination was last updated.

## Import

Log export destinations can be imported using the destination `uuid`, e.g.

```shell
terraform import digitalocean_insights_log_export_destination.example 7c9e6679-7425-40de-944b-e07fc1f90ae7
```

After import, secret header values are not available from the API. If you add the
real secret `value` to configuration, the next apply will overwrite the stored
credential with that value. To keep the existing stored secret after import,
omit the header block's `value` (or set it to `""`) with `secret = true` until
you intentionally rotate it.

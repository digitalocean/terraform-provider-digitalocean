---
page_title: "DigitalOcean: digitalocean_database_metrics_credentials"
subcategory: "Databases"
---

# digitalocean\_database\_metrics\_credentials

Reads the metrics credentials for DigitalOcean database clusters as an [ephemeral resource](https://developer.hashicorp.com/terraform/language/resources/ephemeral). These credentials are account-wide and can be used to access metrics for any database cluster in the account. They are retrieved on each Terraform run and are never stored in the plan or state.

~> **Note:** Ephemeral resources require Terraform 1.10 or later.

## Example Usage

```hcl
ephemeral "digitalocean_database_metrics_credentials" "example" {}

resource "vault_kv_secret_v2" "metrics" {
  mount = "secret"
  name  = "database-metrics"
  data_json_wo = jsonencode({
    username = ephemeral.digitalocean_database_metrics_credentials.example.username
    password = ephemeral.digitalocean_database_metrics_credentials.example.password
  })
  data_json_wo_version = 1
}
```

## Argument Reference

This ephemeral resource doesn't require any arguments.

## Attributes Reference

The following attributes are exported:

* `username` - The username for accessing database metrics.
* `password` - The password for accessing database metrics.

~> **Note:** This ephemeral resource does not store the values it returns, but the `digitalocean_database_metrics_credentials` data source still stores its own copy in state.

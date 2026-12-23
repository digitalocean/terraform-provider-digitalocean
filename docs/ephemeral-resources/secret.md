---
page_title: "DigitalOcean: digitalocean_secret"
subcategory: "Secrets Manager"
---

# digitalocean\_secret

Reads the latest version of a DigitalOcean [Secrets Manager](https://docs.digitalocean.com/products/secrets-manager/) secret as an [ephemeral resource](https://developer.hashicorp.com/terraform/language/resources/ephemeral). The values are retrieved on each Terraform run and are never stored in the plan or state.

Because Terraform does not persist ephemeral values, they can only be used where Terraform also does not persist them: [write-only arguments](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only), other ephemeral resources, and provider configuration. Terraform rejects any other use. There is no `digitalocean_secret` data source, because a data source would copy the values into state.

~> **Note:** Ephemeral resources require Terraform 1.10 or later. To manage the secret itself, use the [`digitalocean_secret` resource](../resources/secret).

## Example Usage

The secret must already exist. Pass it into a write-only argument of another resource:

```hcl
ephemeral "digitalocean_secret" "linear" {
  name   = "production/linear"
  region = "nyc3"
}

resource "digitalocean_action_gateway_provider_credential" "linear" {
  tool_provider      = "linear"
  kind               = "api_key"
  display_name       = "Production key"
  api_key_wo         = ephemeral.digitalocean_secret.linear.values["api_key"]
  api_key_wo_version = 1
}
```

Use a secret in provider configuration:

```hcl
ephemeral "digitalocean_secret" "db" {
  name   = "production/db-credentials"
  region = "nyc3"
}

provider "postgresql" {
  host     = digitalocean_database_cluster.example.host
  port     = digitalocean_database_cluster.example.port
  username = ephemeral.digitalocean_secret.db.values["username"]
  password = ephemeral.digitalocean_secret.db.values["password"]
  sslmode  = "require"
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) The name of the secret.
* `region` - (Required) The slug of the region the secret is stored in, for example `nyc3`.

## Attributes Reference

The following attributes are exported:

* `version` - The version of the secret that was read.
* `values` - (Sensitive) A map of the secret's key/value pairs.

## Behavior

* **The secret must exist when Terraform plans.** Terraform opens an ephemeral resource during the plan whenever its configuration is already known, as the name and region of a secret usually are, and adding `depends_on` did not delay it in Terraform 1.17, the version this was tested with. A configuration cannot create a secret and read it back in the same run: the first plan fails with `Secret not found`. Create the secret first, for example in a separate configuration, or with `terraform apply -target=digitalocean_secret.example` followed by a full `terraform apply`.
* **Latest version only.** The API returns the latest version of a secret. Reading an older version is not supported.
* **A request on every run.** The secret is read each time Terraform plans or applies a configuration that uses it, so a plan and the apply that follows can see different values if the secret changes in between. The DigitalOcean API token that Terraform uses needs permission to read the secret on every run.
* **Errors instead of empty values.** The read fails if the secret does not exist, if it is scheduled for deletion, or if it has no values, so a configuration never runs with an empty secret.

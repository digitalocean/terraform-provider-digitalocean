---
page_title: "DigitalOcean: digitalocean_database_connection_pool"
subcategory: "Databases"
---

# digitalocean\_database\_connection\_pool

Reads a DigitalOcean PostgreSQL database connection pool's credentials as an [ephemeral resource](https://developer.hashicorp.com/terraform/language/resources/ephemeral). The credentials are retrieved on each Terraform run and are never stored in the plan or state.

~> **Note:** Ephemeral resources require Terraform 1.10 or later.

## Example Usage

```hcl
ephemeral "digitalocean_database_connection_pool" "example" {
  cluster_id = digitalocean_database_cluster.example.id
  name       = "pool-01"
}

provider "postgresql" {
  host     = ephemeral.digitalocean_database_connection_pool.example.host
  port     = ephemeral.digitalocean_database_connection_pool.example.port
  database = "pool-01"
  username = ephemeral.digitalocean_database_connection_pool.example.user
  password = ephemeral.digitalocean_database_connection_pool.example.password
  sslmode  = "require"
}
```

## Argument Reference

The following arguments are supported:

* `cluster_id` - (Required) The ID of the source database cluster.
* `name` - (Required) The name of the connection pool.

## Attributes Reference

The following attributes are exported:

* `host` - Connection pool hostname.
* `private_host` - Same as `host`, but only accessible from resources within the account and in the same region.
* `port` - Network port that the connection pool is listening on.
* `uri` - The full URI for connecting to the database connection pool.
* `private_uri` - Same as `uri`, but only accessible from resources within the account and in the same region.
* `db_name` - Name of the connection pool's default database.
* `size` - Size of the connection pool.
* `mode` - The transaction mode for the connection pool.
* `user` - Username for the connection pool's user.
* `password` - Password for the connection pool's user.

~> **Note:** When the provider is configured with a read-only DigitalOcean API token, the API redacts database passwords. In that case `password` will be null and `uri` or `private_uri` may not contain a usable password.

~> **Note:** This ephemeral resource does not store the values it returns, but the `digitalocean_database_connection_pool` resource and data source still store their own copies of the connection pool credentials in state.

Use the [`digitalocean_database_connection_pool` data source](/providers/digitalocean/digitalocean/latest/docs/data-sources/database_connection_pool) for non-sensitive metadata.

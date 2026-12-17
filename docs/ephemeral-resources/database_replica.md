---
page_title: "DigitalOcean: digitalocean_database_replica"
subcategory: "Databases"
---

# digitalocean\_database\_replica

Reads a DigitalOcean database read replica's credentials as an [ephemeral resource](https://developer.hashicorp.com/terraform/language/resources/ephemeral). The credentials are retrieved on each Terraform run and are never stored in the plan or state.

~> **Note:** Ephemeral resources require Terraform 1.10 or later.

## Example Usage

```hcl
ephemeral "digitalocean_database_replica" "example" {
  cluster_id = digitalocean_database_cluster.example.id
  name       = "read-replica"
}

provider "postgresql" {
  host     = ephemeral.digitalocean_database_replica.example.host
  port     = ephemeral.digitalocean_database_replica.example.port
  database = ephemeral.digitalocean_database_replica.example.database
  username = ephemeral.digitalocean_database_replica.example.user
  password = ephemeral.digitalocean_database_replica.example.password
  sslmode  = "require"
}
```

## Argument Reference

The following arguments are supported:

* `cluster_id` - (Required) The ID of the source database cluster.
* `name` - (Required) The name of the read replica.

## Attributes Reference

The following attributes are exported:

* `uuid` - The UUID of the database replica.
* `region` - The region where the replica is running.
* `host` - Database replica's hostname.
* `private_host` - Same as `host`, but only accessible from resources within the account and in the same region.
* `port` - Network port that the database replica is listening on.
* `uri` - The full URI for connecting to the database replica.
* `private_uri` - Same as `uri`, but only accessible from resources within the account and in the same region.
* `database` - Name of the replica's default database.
* `user` - Username for the replica's default user.
* `password` - Password for the replica's default user.

~> **Note:** When the provider is configured with a read-only DigitalOcean API token, the API redacts database passwords. In that case `password` will be null and `uri` or `private_uri` may not contain a usable password.

~> **Note:** This ephemeral resource does not store the values it returns, but the `digitalocean_database_replica` resource and data source still store their own copies of the replica credentials in state.

Use the [`digitalocean_database_replica` data source](/providers/digitalocean/digitalocean/latest/docs/data-sources/database_replica) for non-sensitive metadata.

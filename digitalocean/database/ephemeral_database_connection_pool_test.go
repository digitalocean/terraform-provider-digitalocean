package database_test

import (
	"fmt"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccDigitalOceanDatabaseConnectionPool_Ephemeral(t *testing.T) {
	databaseClusterName := acceptance.RandomTestName()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.TestAccPreCheck(t) },
		ProtoV5ProviderFactories: acceptance.TestAccProtoV5ProviderFactories,
		ExternalProviders: map[string]resource.ExternalProvider{
			"postgresql": {
				Source:            "cyrilgdn/postgresql",
				VersionConstraint: "1.22.0",
			},
			"time": {
				Source:            "hashicorp/time",
				VersionConstraint: "0.12.1",
			},
		},
		CheckDestroy: testAccCheckDigitalOceanDatabaseClusterDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(testAccDigitalOceanDatabaseConnectionPoolEphemeralConfig, databaseClusterName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemAttr("data.postgresql_schemas.pool", "schemas.*", "public"),
				),
			},
		},
	})
}

const testAccDigitalOceanDatabaseConnectionPoolEphemeralConfig = `
resource "digitalocean_database_cluster" "foobar" {
  name       = "%s"
  engine     = "pg"
  version    = "17"
  size       = "db-s-1vcpu-1gb"
  region     = "nyc1"
  node_count = 1
}

resource "digitalocean_database_connection_pool" "pool" {
  cluster_id = digitalocean_database_cluster.foobar.id
  name       = "pool-01"
  mode       = "session"
  size       = 5
  db_name    = "defaultdb"
  user       = "doadmin"
}

# PgBouncer takes a short while to start serving a newly created pool.
resource "time_sleep" "pool_ready" {
  create_duration = "60s"
  triggers = {
    name = digitalocean_database_connection_pool.pool.name
  }
}

ephemeral "digitalocean_database_connection_pool" "pool" {
  cluster_id = digitalocean_database_cluster.foobar.id
  name       = time_sleep.pool_ready.triggers["name"]
}

provider "postgresql" {
  host      = ephemeral.digitalocean_database_connection_pool.pool.host
  port      = ephemeral.digitalocean_database_connection_pool.pool.port
  database  = time_sleep.pool_ready.triggers["name"]
  username  = ephemeral.digitalocean_database_connection_pool.pool.user
  password  = ephemeral.digitalocean_database_connection_pool.pool.password
  sslmode   = "require"
  superuser = false
}

data "postgresql_schemas" "pool" {
  database = time_sleep.pool_ready.triggers["name"]
}
`

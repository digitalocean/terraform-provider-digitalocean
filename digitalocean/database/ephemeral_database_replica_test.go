package database_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccDigitalOceanDatabaseReplica_Ephemeral(t *testing.T) {
	databaseClusterName := acceptance.RandomTestName()
	databaseReplicaName := acceptance.RandomTestName()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.TestAccPreCheck(t) },
		ProtoV5ProviderFactories: acceptance.TestAccProtoV5ProviderFactories,
		ExternalProviders: map[string]resource.ExternalProvider{
			"postgresql": {
				Source:            "cyrilgdn/postgresql",
				VersionConstraint: "1.22.0",
			},
		},
		CheckDestroy: testAccCheckDigitalOceanDatabaseClusterDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(testAccDigitalOceanDatabaseReplicaEphemeralConfig, databaseClusterName, databaseReplicaName),
				// The postgresql provider reads inside a read-write transaction, which a
				// replica rejects only after the ephemeral credentials have authenticated.
				ExpectError: regexp.MustCompile("cannot set transaction read-write mode during recovery"),
			},
		},
	})
}

const testAccDigitalOceanDatabaseReplicaEphemeralConfig = `
resource "digitalocean_database_cluster" "foobar" {
  name       = "%s"
  engine     = "pg"
  version    = "17"
  size       = "db-s-1vcpu-1gb"
  region     = "nyc1"
  node_count = 1
}

resource "digitalocean_database_replica" "replica" {
  cluster_id = digitalocean_database_cluster.foobar.id
  name       = "%s"
  size       = "db-s-1vcpu-1gb"
  region     = "nyc1"
}

ephemeral "digitalocean_database_replica" "replica" {
  cluster_id = digitalocean_database_cluster.foobar.id
  name       = digitalocean_database_replica.replica.name
}

provider "postgresql" {
  host      = ephemeral.digitalocean_database_replica.replica.host
  port      = ephemeral.digitalocean_database_replica.replica.port
  database  = ephemeral.digitalocean_database_replica.replica.database
  username  = ephemeral.digitalocean_database_replica.replica.user
  password  = ephemeral.digitalocean_database_replica.replica.password
  sslmode   = "require"
  superuser = false
}

data "postgresql_schemas" "replica" {
  database = digitalocean_database_cluster.foobar.database
}
`

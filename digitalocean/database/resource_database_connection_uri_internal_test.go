package database

import (
	"testing"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestBuildDBConnectionURIWithoutEngineAttribute(t *testing.T) {
	resources := map[string]*schema.Resource{
		"connection_pool": ResourceDigitalOceanDatabaseConnectionPool(),
		"replica":         ResourceDigitalOceanDatabaseReplica(),
	}

	for name, r := range resources {
		t.Run(name, func(t *testing.T) {
			d := r.TestResourceData()
			if err := d.Set("password", "secret"); err != nil {
				t.Fatal(err)
			}

			uri, err := buildDBConnectionURI(&godo.DatabaseConnection{
				URI:  "postgresql://doadmin@example.com:25060/defaultdb?sslmode=require",
				User: "doadmin",
			}, d)
			if err != nil {
				t.Fatal(err)
			}

			want := "postgresql://doadmin:secret@example.com:25060/defaultdb?sslmode=require"
			if uri != want {
				t.Fatalf("expected %q, got %q", want, uri)
			}
		})
	}
}

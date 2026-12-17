package database

import (
	"context"
	"strings"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
)

func TestDatabaseEphemeralResourcesOpenWithoutClient(t *testing.T) {
	resources := map[string]ephemeral.EphemeralResource{
		"connection pool":     &databaseConnectionPoolEphemeralResource{},
		"replica":             &databaseReplicaEphemeralResource{},
		"metrics credentials": &databaseMetricsCredentialsEphemeralResource{},
	}

	for name, resource := range resources {
		t.Run(name, func(t *testing.T) {
			var resp ephemeral.OpenResponse
			resource.Open(context.Background(), ephemeral.OpenRequest{}, &resp)

			if !resp.Diagnostics.HasError() {
				t.Fatal("expected an error when the provider client is nil")
			}
		})
	}
}

func TestBuildEphemeralConnectionInfo(t *testing.T) {
	tests := []struct {
		name            string
		privatePassword string
		expectedPrivate string
	}{
		{name: "uses private connection password", privatePassword: "private-secret", expectedPrivate: "app:private-secret@"},
		{name: "falls back to public password", privatePassword: "", expectedPrivate: "app:secret@"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &godo.DatabaseConnection{
				Host:     "public.example.com",
				Port:     25061,
				Database: "pool",
				User:     "app",
				Password: "secret",
				URI:      "postgres://app:secret@public.example.com:25061/pool?sslmode=require",
			}
			privateConn := &godo.DatabaseConnection{
				Host:     "private.example.com",
				Port:     25061,
				User:     "app",
				Password: tt.privatePassword,
				URI:      "postgres://app@private.example.com:25061/pool?sslmode=require",
			}

			info, err := buildEphemeralConnectionInfo(conn, privateConn)
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}

			if got := info.Password.ValueString(); got != "secret" {
				t.Fatalf("expected password %q, got %q", "secret", got)
			}
			if got := info.URI.ValueString(); !strings.Contains(got, "app:secret@") {
				t.Fatalf("expected public URI to contain credentials, got %q", got)
			}
			if got := info.PrivateURI.ValueString(); !strings.Contains(got, tt.expectedPrivate) {
				t.Fatalf("expected private URI to contain %q, got %q", tt.expectedPrivate, got)
			}
		})
	}
}

func TestBuildEphemeralConnectionInfoWithoutConnections(t *testing.T) {
	info, err := buildEphemeralConnectionInfo(nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if !info.Host.IsNull() || !info.Port.IsNull() || !info.Password.IsNull() || !info.URI.IsNull() || !info.PrivateURI.IsNull() {
		t.Fatal("expected all connection attributes to be null")
	}
}

func TestPopulateDatabaseConnectionPoolEphemeralModel(t *testing.T) {
	pool := &godo.DatabasePool{
		User:     "app",
		Name:     "pool",
		Size:     10,
		Database: "defaultdb",
		Mode:     "transaction",
		Connection: &godo.DatabaseConnection{
			Host:     "public.example.com",
			Port:     25061,
			User:     "app",
			Password: "secret",
			URI:      "postgres://app:secret@public.example.com:25061/pool?sslmode=require",
		},
	}

	var data databaseConnectionPoolEphemeralModel
	if err := populateDatabaseConnectionPoolEphemeralModel(&data, pool); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if got := data.Mode.ValueString(); got != "transaction" {
		t.Fatalf("expected mode %q, got %q", "transaction", got)
	}
	if got := data.Size.ValueInt64(); got != 10 {
		t.Fatalf("expected size %d, got %d", 10, got)
	}
	if got := data.Password.ValueString(); got != "secret" {
		t.Fatalf("expected password %q, got %q", "secret", got)
	}
	if !data.PrivateURI.IsNull() {
		t.Fatalf("expected null private URI, got %q", data.PrivateURI.ValueString())
	}
}

func TestPopulateDatabaseReplicaEphemeralModel(t *testing.T) {
	replica := &godo.DatabaseReplica{
		ID:     "replica-id",
		Name:   "replica",
		Region: "nyc1",
		Connection: &godo.DatabaseConnection{
			Host:     "replica.example.com",
			Port:     25060,
			Database: "defaultdb",
			User:     "doadmin",
			Password: "secret",
			URI:      "postgres://doadmin:secret@replica.example.com:25060/defaultdb?sslmode=require",
		},
	}

	var data databaseReplicaEphemeralModel
	if err := populateDatabaseReplicaEphemeralModel(&data, replica); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if got := data.UUID.ValueString(); got != "replica-id" {
		t.Fatalf("expected UUID %q, got %q", "replica-id", got)
	}
	if got := data.User.ValueString(); got != "doadmin" {
		t.Fatalf("expected user %q, got %q", "doadmin", got)
	}
	if got := data.URI.ValueString(); !strings.Contains(got, "doadmin:secret@") {
		t.Fatalf("expected URI to contain credentials, got %q", got)
	}
}

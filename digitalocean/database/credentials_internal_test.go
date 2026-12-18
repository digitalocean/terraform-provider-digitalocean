package database

import (
	"context"
	"strings"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const testDBPassword = "api-returned-password"

func testConnection(host string) *godo.DatabaseConnection {
	return &godo.DatabaseConnection{
		URI:      "postgresql://doadmin:" + testDBPassword + "@" + host + ":25060/defaultdb?sslmode=require",
		Host:     host,
		Port:     25060,
		User:     "doadmin",
		Password: testDBPassword,
		Database: "defaultdb",
	}
}

type credentialCase struct {
	resource *schema.Resource
	secrets  []string
	set      func(d *schema.ResourceData) error
}

func credentialCases() map[string]credentialCase {
	return map[string]credentialCase{
		"cluster": {
			resource: ResourceDigitalOceanDatabaseCluster(),
			secrets:  []string{"password", "uri", "private_uri", "ui_password", "ui_uri"},
			set: func(d *schema.ResourceData) error {
				db := &godo.Database{
					EngineSlug:        "pg",
					Connection:        testConnection("db.example.com"),
					PrivateConnection: testConnection("private-db.example.com"),
					UIConnection: &godo.DatabaseConnection{
						URI:      "https://doadmin:" + testDBPassword + "@ui.example.com:443",
						Host:     "ui.example.com",
						User:     "doadmin",
						Password: testDBPassword,
					},
				}
				if err := setDatabaseConnectionInfo(db, d); err != nil {
					return err
				}
				return setUIConnectionInfo(db, d)
			},
		},
		"user": {
			resource: ResourceDigitalOceanDatabaseUser(),
			secrets:  []string{"password", "access_cert", "access_key"},
			set: func(d *schema.ResourceData) error {
				setDatabaseUserAttributes(d, &godo.DatabaseUser{
					Name:       "app",
					Password:   testDBPassword,
					AccessCert: "cert-" + testDBPassword,
					AccessKey:  "key-" + testDBPassword,
				})
				return nil
			},
		},
		"replica": {
			resource: ResourceDigitalOceanDatabaseReplica(),
			secrets:  []string{"password", "uri", "private_uri"},
			set: func(d *schema.ResourceData) error {
				return setReplicaConnectionInfo(&godo.DatabaseReplica{
					Connection:        testConnection("replica.example.com"),
					PrivateConnection: testConnection("private-replica.example.com"),
				}, d)
			},
		},
		"connection pool": {
			resource: ResourceDigitalOceanDatabaseConnectionPool(),
			secrets:  []string{"password", "uri", "private_uri"},
			set: func(d *schema.ResourceData) error {
				return setConnectionPoolInfo(&godo.DatabasePool{
					Connection:        testConnection("pool.example.com"),
					PrivateConnection: testConnection("private-pool.example.com"),
				}, d)
			},
		},
	}
}

func TestDatabaseSkipCredentialsClearsSecrets(t *testing.T) {
	for name, tc := range credentialCases() {
		t.Run(name, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, tc.resource.Schema, map[string]interface{}{"skip_credentials": true})
			d.SetId("test-id")
			if err := d.Set("password", "previously-stored"); err != nil {
				t.Fatal(err)
			}
			if err := tc.set(d); err != nil {
				t.Fatal(err)
			}

			for _, k := range tc.secrets {
				if v := d.Get(k).(string); v != "" {
					t.Errorf("%s = %q, expected it to be empty", k, v)
				}
			}
			for k, v := range d.State().Attributes {
				if strings.Contains(v, testDBPassword) || strings.Contains(v, "previously-stored") {
					t.Errorf("state attribute %s still holds a credential", k)
				}
			}
		})
	}
}

func TestDatabaseCredentialsStoredByDefault(t *testing.T) {
	for name, tc := range credentialCases() {
		t.Run(name, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, tc.resource.Schema, map[string]interface{}{})
			if err := tc.set(d); err != nil {
				t.Fatal(err)
			}

			for _, k := range tc.secrets {
				if v := d.Get(k).(string); !strings.Contains(v, testDBPassword) {
					t.Errorf("%s = %q, expected it to hold the API credential", k, v)
				}
			}
		})
	}
}

func TestDatabaseClusterDataSourceStillStoresCredentials(t *testing.T) {
	d := schema.TestResourceDataRaw(t, DataSourceDigitalOceanDatabaseCluster().Schema, map[string]interface{}{})
	if err := setDatabaseConnectionInfo(&godo.Database{
		EngineSlug: "pg",
		Connection: testConnection("db.example.com"),
	}, d); err != nil {
		t.Fatal(err)
	}

	if got := d.Get("password").(string); got != testDBPassword {
		t.Errorf("password = %q, expected %q", got, testDBPassword)
	}
}

func TestDatabaseSkipCredentialsDiff(t *testing.T) {
	r := ResourceDigitalOceanDatabaseConnectionPool()
	base := map[string]interface{}{
		"cluster_id": "cluster-1",
		"name":       "pool",
		"mode":       "transaction",
		"size":       5,
		"db_name":    "defaultdb",
	}

	for name, tc := range map[string]struct {
		stateSkip, configSkip bool
		wantComputed          bool
	}{
		"turn on":   {stateSkip: false, configSkip: true, wantComputed: true},
		"turn off":  {stateSkip: true, configSkip: false, wantComputed: true},
		"unchanged": {stateSkip: true, configSkip: true, wantComputed: false},
	} {
		t.Run(name, func(t *testing.T) {
			state := schema.TestResourceDataRaw(t, r.Schema, withSkipCredentials(base, tc.stateSkip))
			state.SetId("cluster-1/pool")
			for _, k := range []string{"password", "uri", "private_uri"} {
				v := ""
				if !tc.stateSkip {
					v = testDBPassword
				}
				if err := state.Set(k, v); err != nil {
					t.Fatal(err)
				}
			}

			diff, err := r.Diff(context.Background(), state.State(), terraform.NewResourceConfigRaw(withSkipCredentials(base, tc.configSkip)), nil)
			if err != nil {
				t.Fatal(err)
			}

			for _, k := range []string{"password", "uri", "private_uri"} {
				computed := diff != nil && diff.Attributes[k] != nil && diff.Attributes[k].NewComputed
				if computed != tc.wantComputed {
					t.Errorf("%s computed = %t, expected %t", k, computed, tc.wantComputed)
				}
			}
			if diff != nil && diff.RequiresNew() {
				t.Error("toggling skip_credentials must not replace the pool")
			}
		})
	}
}

func withSkipCredentials(base map[string]interface{}, skip bool) map[string]interface{} {
	m := make(map[string]interface{}, len(base)+1)
	for k, v := range base {
		m[k] = v
	}
	if skip {
		m["skip_credentials"] = true
	}
	return m
}

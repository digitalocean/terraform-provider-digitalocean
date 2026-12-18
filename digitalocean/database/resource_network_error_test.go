package database_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/database"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// clientLosing returns a provider configuration whose requests with the given
// method get no response at all. Other requests are served by handler.
func clientLosing(t *testing.T, method string, handler http.HandlerFunc) interface{} {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == method {
			panic(http.ErrAbortHandler)
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)

	meta, err := (&config.Config{Token: "token", APIEndpoint: server.URL}).Client()
	if err != nil {
		t.Fatal(err)
	}
	return meta
}

func TestDatabaseConnectionPoolReadNetworkError(t *testing.T) {
	meta := clientLosing(t, http.MethodGet, nil)
	r := database.ResourceDigitalOceanDatabaseConnectionPool()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{})
	d.SetId("cluster/pool")

	diags := r.ReadContext(context.Background(), d, meta)

	if !diags.HasError() {
		t.Fatal("expected the request error to be returned")
	}
	if d.Id() == "" {
		t.Fatal("the connection pool must stay in state")
	}
}

func TestDatabaseReplicaCreateNetworkError(t *testing.T) {
	meta := clientLosing(t, http.MethodPost, nil)
	r := database.ResourceDigitalOceanDatabaseReplica()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"cluster_id": "cluster",
		"name":       "replica",
	})

	diags := r.CreateContext(context.Background(), d, meta)

	if !diags.HasError() {
		t.Fatal("expected the request error to be returned")
	}
}

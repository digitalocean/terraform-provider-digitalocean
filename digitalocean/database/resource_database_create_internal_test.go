package database

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func respond(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}
}

func dropConnection(http.ResponseWriter, *http.Request) {
	panic(http.ErrAbortHandler)
}

func startAPI(t *testing.T, routes map[string]http.HandlerFunc) *config.CombinedConfig {
	t.Helper()

	mux := http.NewServeMux()
	for pattern, handler := range routes {
		mux.HandleFunc(pattern, handler)
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client, err := (&config.Config{Token: "test-token", APIEndpoint: server.URL}).Client()
	if err != nil {
		t.Fatalf("error building client: %s", err)
	}
	return client
}

func TestDatabaseFailedCreateKeepsState(t *testing.T) {
	interval := databasePollInterval
	databasePollInterval = time.Millisecond
	t.Cleanup(func() { databasePollInterval = interval })

	cluster := map[string]interface{}{
		"name":       "test",
		"engine":     "mongodb",
		"version":    "8",
		"size":       "db-s-1vcpu-1gb",
		"region":     "ams3",
		"node_count": 1,
		"timeouts":   map[string]interface{}{"create": "5ms"},
	}
	replica := map[string]interface{}{
		"cluster_id": "cluster-id",
		"name":       "test",
	}

	const (
		clusterID   = "cluster-id"
		replicaID   = "cluster-id/replicas/test"
		clusterBody = `{"database": {"id": "cluster-id", "name": "test", "status": "creating", "connection": {"user": "doadmin", "password": "secret"}}}`
		replicaBody = `{"replica": {"id": "replica-uuid", "name": "test", "status": "forking", "connection": {"user": "doadmin", "password": "secret"}}}`
		errorBody   = `{"id": "server_error", "message": "Server Error"}`
	)

	for name, tc := range map[string]struct {
		resource *schema.Resource
		config   map[string]interface{}
		path     string
		create   http.HandlerFunc
		status   http.HandlerFunc
		wantID   string
	}{
		"cluster, status check fails": {
			ResourceDigitalOceanDatabaseCluster(), cluster, "/v2/databases",
			respond(http.StatusCreated, clusterBody), respond(http.StatusInternalServerError, errorBody), clusterID,
		},
		"cluster, status check gets no response": {
			ResourceDigitalOceanDatabaseCluster(), cluster, "/v2/databases",
			respond(http.StatusCreated, clusterBody), dropConnection, clusterID,
		},
		"cluster, never ready": {
			ResourceDigitalOceanDatabaseCluster(), cluster, "/v2/databases",
			respond(http.StatusCreated, clusterBody), respond(http.StatusOK, clusterBody), clusterID,
		},
		"cluster, create refused": {
			ResourceDigitalOceanDatabaseCluster(), cluster, "/v2/databases",
			respond(http.StatusUnprocessableEntity, errorBody), respond(http.StatusNotFound, errorBody), "",
		},
		"replica, status check fails": {
			ResourceDigitalOceanDatabaseReplica(), replica, "/v2/databases/cluster-id/replicas",
			respond(http.StatusCreated, replicaBody), respond(http.StatusInternalServerError, errorBody), replicaID,
		},
		"replica, status check gets no response": {
			ResourceDigitalOceanDatabaseReplica(), replica, "/v2/databases/cluster-id/replicas",
			respond(http.StatusCreated, replicaBody), dropConnection, replicaID,
		},
		"replica, never ready": {
			ResourceDigitalOceanDatabaseReplica(), replica, "/v2/databases/cluster-id/replicas",
			respond(http.StatusCreated, replicaBody), respond(http.StatusOK, replicaBody), replicaID,
		},
		"replica, create refused": {
			ResourceDigitalOceanDatabaseReplica(), replica, "/v2/databases/cluster-id/replicas",
			respond(http.StatusUnprocessableEntity, errorBody), respond(http.StatusNotFound, errorBody), "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			client := startAPI(t, map[string]http.HandlerFunc{
				"POST " + tc.path:                            tc.create,
				"GET /v2/databases/cluster-id":               tc.status,
				"GET /v2/databases/cluster-id/replicas/test": tc.status,
			})
			diff, err := tc.resource.Diff(context.Background(), nil, terraform.NewResourceConfigRaw(tc.config), client)
			if err != nil {
				t.Fatalf("diff returned error: %s", err)
			}

			state, diags := tc.resource.Apply(context.Background(), nil, diff, client)

			if !diags.HasError() {
				t.Error("expected create to return an error")
			}
			if tc.wantID == "" {
				if state != nil && state.ID != "" {
					t.Errorf("ID = %q, expected none", state.ID)
				}
				return
			}
			if state == nil || state.ID != tc.wantID {
				t.Fatalf("state = %v, expected ID %q", state, tc.wantID)
			}
			// MongoDB returns the password only once, in the response to the create request.
			if got := state.Attributes["password"]; got != "secret" {
				t.Errorf("password = %q, expected it to be kept", got)
			}
		})
	}
}

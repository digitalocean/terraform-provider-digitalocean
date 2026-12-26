package kubernetes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const testNodePoolID = "cdda885e-7663-40c8-bc74-3a036c66545d"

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

func clusterInState(state string) string {
	return fmt.Sprintf(`{"kubernetes_cluster": {
		"id": %q,
		"name": "test",
		"status": {"state": %q},
		"maintenance_policy": {"start_time": "00:00", "day": "any"}
	}}`, testClusterID, state)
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

// applyNew creates a resource with a create timeout of a few polls.
func applyNew(t *testing.T, r *schema.Resource, raw map[string]interface{}, meta interface{}) (*terraform.InstanceState, diag.Diagnostics) {
	t.Helper()

	interval := kubernetesPollInterval
	kubernetesPollInterval = time.Millisecond
	t.Cleanup(func() { kubernetesPollInterval = interval })

	raw["timeouts"] = map[string]interface{}{"create": "5ms"}
	diff, err := r.Diff(context.Background(), nil, terraform.NewResourceConfigRaw(raw), meta)
	if err != nil {
		t.Fatalf("diff returned error: %s", err)
	}
	return r.Apply(context.Background(), nil, diff, meta)
}

func TestKubernetesFailedCreateKeepsID(t *testing.T) {
	cluster := map[string]interface{}{
		"name":    "test",
		"region":  "ams3",
		"version": "1.32.2-do.0",
		"node_pool": []interface{}{map[string]interface{}{
			"name":       "default",
			"size":       "s-1vcpu-2gb",
			"node_count": 1,
		}},
	}
	nodePool := map[string]interface{}{
		"cluster_id": testClusterID,
		"name":       "test",
		"size":       "s-1vcpu-2gb",
		"node_count": 1,
	}

	const (
		clustersPath = "/v2/kubernetes/clusters"
		clusterPath  = clustersPath + "/" + testClusterID
		poolsPath    = clusterPath + "/node_pools"
		poolPath     = poolsPath + "/" + testNodePoolID
		poolBody     = `{"node_pool": {"id": "` + testNodePoolID + `", "name": "test", "count": 1, "nodes": [{"status": {"state": "provisioning"}}]}}`
		errorBody    = `{"id": "server_error", "message": "Server Error"}`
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
			ResourceDigitalOceanKubernetesCluster(), cluster, clustersPath,
			respond(http.StatusCreated, clusterInState("provisioning")), respond(http.StatusInternalServerError, errorBody), testClusterID,
		},
		"cluster, status check gets no response": {
			ResourceDigitalOceanKubernetesCluster(), cluster, clustersPath,
			respond(http.StatusCreated, clusterInState("provisioning")), dropConnection, testClusterID,
		},
		"cluster, not found": {
			ResourceDigitalOceanKubernetesCluster(), cluster, clustersPath,
			respond(http.StatusCreated, clusterInState("provisioning")), respond(http.StatusNotFound, errorBody), testClusterID,
		},
		"cluster, never ready": {
			ResourceDigitalOceanKubernetesCluster(), cluster, clustersPath,
			respond(http.StatusCreated, clusterInState("provisioning")), respond(http.StatusOK, clusterInState("provisioning")), testClusterID,
		},
		"cluster, ends in error": {
			ResourceDigitalOceanKubernetesCluster(), cluster, clustersPath,
			respond(http.StatusCreated, clusterInState("provisioning")), respond(http.StatusOK, clusterInState("error")), testClusterID,
		},
		"cluster, create refused": {
			ResourceDigitalOceanKubernetesCluster(), cluster, clustersPath,
			respond(http.StatusUnprocessableEntity, errorBody), respond(http.StatusNotFound, errorBody), "",
		},
		"node pool, status check fails": {
			ResourceDigitalOceanKubernetesNodePool(), nodePool, poolsPath,
			respond(http.StatusCreated, poolBody), respond(http.StatusInternalServerError, errorBody), testNodePoolID,
		},
		"node pool, status check gets no response": {
			ResourceDigitalOceanKubernetesNodePool(), nodePool, poolsPath,
			respond(http.StatusCreated, poolBody), dropConnection, testNodePoolID,
		},
		"node pool, not found": {
			ResourceDigitalOceanKubernetesNodePool(), nodePool, poolsPath,
			respond(http.StatusCreated, poolBody), respond(http.StatusNotFound, errorBody), testNodePoolID,
		},
		"node pool, never ready": {
			ResourceDigitalOceanKubernetesNodePool(), nodePool, poolsPath,
			respond(http.StatusCreated, poolBody), respond(http.StatusOK, poolBody), testNodePoolID,
		},
		"node pool, create refused": {
			ResourceDigitalOceanKubernetesNodePool(), nodePool, poolsPath,
			respond(http.StatusUnprocessableEntity, errorBody), respond(http.StatusNotFound, errorBody), "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			client := startAPI(t, map[string]http.HandlerFunc{
				"POST " + tc.path:    tc.create,
				"GET " + clusterPath: tc.status,
				"GET " + poolPath:    tc.status,
			})

			state, diags := applyNew(t, tc.resource, tc.config, client)

			if !diags.HasError() {
				t.Error("expected create to return an error")
			}
			id := ""
			if state != nil {
				id = state.ID
			}
			if id != tc.wantID {
				t.Errorf("ID = %q, expected %q", id, tc.wantID)
			}
		})
	}
}

func TestKubernetesCreateWaitNotFound(t *testing.T) {
	interval := kubernetesPollInterval
	kubernetesPollInterval = time.Millisecond
	t.Cleanup(func() { kubernetesPollInterval = interval })

	const clusterPath = "/v2/kubernetes/clusters/" + testClusterID

	waits := map[string]struct {
		path  string
		ready string
		wait  func(*config.CombinedConfig) error
	}{
		"cluster": {
			clusterPath, clusterInState("running"),
			func(client *config.CombinedConfig) error {
				d := schema.TestResourceDataRaw(t, ResourceDigitalOceanKubernetesCluster().Schema, map[string]interface{}{})
				d.SetId(testClusterID)
				_, err := waitForKubernetesClusterCreate(client.GodoClient(), d)
				return err
			},
		},
		"node pool": {
			clusterPath + "/node_pools/" + testNodePoolID, `{"node_pool": {"count": 1, "nodes": [{"status": {"state": "running"}}]}}`,
			func(client *config.CombinedConfig) error {
				return waitForKubernetesNodePoolCreate(client.GodoClient(), time.Minute, testClusterID, testNodePoolID)
			},
		},
	}

	for name, tc := range waits {
		for _, notFounds := range []int32{maxNotFoundPolls, maxNotFoundPolls + 1} {
			t.Run(fmt.Sprintf("%s, %d in a row", name, notFounds), func(t *testing.T) {
				var gets atomic.Int32
				client := startAPI(t, map[string]http.HandlerFunc{
					"GET " + tc.path: func(w http.ResponseWriter, r *http.Request) {
						if gets.Add(1) <= notFounds {
							respond(http.StatusNotFound, `{"id": "not_found", "message": "not found"}`)(w, r)
							return
						}
						respond(http.StatusOK, tc.ready)(w, r)
					},
				})

				err := tc.wait(client)

				if wantError := notFounds > maxNotFoundPolls; (err != nil) != wantError {
					t.Errorf("wait returned %v, expected an error: %t", err, wantError)
				}
				if n := gets.Load(); n != maxNotFoundPolls+1 {
					t.Errorf("status checks = %d, expected %d", n, maxNotFoundPolls+1)
				}
			})
		}
	}
}

func TestKubernetesClusterReadWithoutCredentials(t *testing.T) {
	expired := []interface{}{map[string]interface{}{
		"token":      "old-token",
		"expires_at": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
	}}

	for name, tc := range map[string]struct {
		state      string
		kubeConfig []interface{}
		wantError  bool
	}{
		"provisioning":                   {"provisioning", nil, false},
		"error":                          {"error", nil, false},
		"running":                        {"running", nil, true},
		"error with expired credentials": {"error", expired, true},
	} {
		t.Run(name, func(t *testing.T) {
			client := startAPI(t, map[string]http.HandlerFunc{
				"GET /v2/kubernetes/clusters/" + testClusterID:                  respond(http.StatusOK, clusterInState(tc.state)),
				"GET /v2/kubernetes/clusters/" + testClusterID + "/credentials": respond(http.StatusPreconditionFailed, `{"message": "not available"}`),
			})
			d := schema.TestResourceDataRaw(t, ResourceDigitalOceanKubernetesCluster().Schema, map[string]interface{}{})
			d.SetId(testClusterID)
			if err := d.Set("kube_config", tc.kubeConfig); err != nil {
				t.Fatalf("error setting kube_config: %s", err)
			}

			diags := resourceDigitalOceanKubernetesClusterRead(context.Background(), d, client)

			if diags.HasError() != tc.wantError {
				t.Errorf("read returned %v, expected an error: %t", diags, tc.wantError)
			}
			if d.Id() != testClusterID {
				t.Errorf("ID = %q, expected %q", d.Id(), testClusterID)
			}
			if tc.kubeConfig != nil {
				if got := d.Get("kube_config.0.token"); got != "old-token" {
					t.Errorf("kube_config.0.token = %q, expected the old value", got)
				}
			}
		})
	}
}

func TestKubernetesClusterReadWithoutMaintenancePolicy(t *testing.T) {
	client := startAPI(t, map[string]http.HandlerFunc{
		"GET /v2/kubernetes/clusters/" + testClusterID: respond(http.StatusOK, `{"kubernetes_cluster": {"id": "`+testClusterID+`", "status": {"state": "provisioning"}}}`),
	})
	d := schema.TestResourceDataRaw(t, ResourceDigitalOceanKubernetesCluster().Schema, map[string]interface{}{"skip_kube_config": true})
	d.SetId(testClusterID)

	if diags := resourceDigitalOceanKubernetesClusterRead(context.Background(), d, client); diags.HasError() {
		t.Fatalf("read returned error: %v", diags)
	}
}

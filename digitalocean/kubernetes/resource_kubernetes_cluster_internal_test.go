package kubernetes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const testClusterID = "1c2f814e-33f2-4284-9104-6799104ceb0c"

// startSSORequiredClusterAPI serves an SSO-required cluster and counts credentials requests.
func startSSORequiredClusterAPI(t *testing.T, credentialsGets *atomic.Int32) *config.CombinedConfig {
	t.Helper()

	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	mux.HandleFunc("/v2/kubernetes/clusters/"+testClusterID, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"kubernetes_cluster": {
			"id": %q,
			"name": "sso-cluster",
			"region": "ams3",
			"status": {"state": "running"},
			"created_at": "2026-03-20T00:00:00Z",
			"updated_at": "2026-03-20T00:00:00Z",
			"maintenance_policy": {"start_time": "00:00", "day": "any"},
			"sso": {"enabled": true, "required": true}
		}}`, testClusterID)
	})

	mux.HandleFunc("/v2/kubernetes/clusters/"+testClusterID+"/credentials", func(w http.ResponseWriter, r *http.Request) {
		credentialsGets.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		fmt.Fprint(w, `{"id": "unprocessable_entity", "message": "cluster requires SSO, but a token kubeconfig was requested"}`)
	})

	cfg := &config.Config{
		Token:            "test-token",
		APIEndpoint:      server.URL,
		HTTPRetryMax:     1,
		HTTPRetryWaitMin: 0.01,
		HTTPRetryWaitMax: 0.01,
	}
	client, err := cfg.Client()
	if err != nil {
		t.Fatalf("error building client: %s", err)
	}

	return client
}

func TestSetKubeConfigExpireSeconds(t *testing.T) {
	tests := []struct {
		name       string
		configured bool
		value      int
		wantAPI    int
		wantState  int
	}{
		{name: "configured", configured: true, value: 3600, wantAPI: 3600, wantState: 3600},
		{name: "explicit zero", configured: true, value: 0, wantAPI: 604800, wantState: 0},
		{name: "unset", wantAPI: 604800, wantState: 0},
	}

	schemas := map[string]map[string]*schema.Schema{
		"resource":    ResourceDigitalOceanKubernetesCluster().Schema,
		"data source": DataSourceDigitalOceanKubernetesCluster().Schema,
	}

	for schemaName, resourceSchema := range schemas {
		for _, tt := range tests {
			t.Run(schemaName+"/"+tt.name, func(t *testing.T) {
				var expirySeconds string
				requests := 0
				mux := http.NewServeMux()
				server := httptest.NewServer(mux)
				t.Cleanup(server.Close)

				mux.HandleFunc("/v2/kubernetes/clusters/"+testClusterID+"/credentials", func(w http.ResponseWriter, r *http.Request) {
					requests++
					expirySeconds = r.URL.Query().Get("expiry_seconds")
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprintf(w, `{"server":"https://example.com","token":"test-token","expires_at":%q}`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
				})

				cfg := &config.Config{
					Token:            "test-token",
					APIEndpoint:      server.URL,
					HTTPRetryMax:     1,
					HTTPRetryWaitMin: 0.01,
					HTTPRetryWaitMax: 0.01,
				}
				client, err := cfg.Client()
				if err != nil {
					t.Fatalf("error building client: %s", err)
				}

				values := map[string]interface{}{}
				if tt.configured {
					values["kubeconfig_expire_seconds"] = tt.value
				}
				d := schema.TestResourceDataRaw(t, resourceSchema, values)
				cluster := &godo.KubernetesCluster{ID: testClusterID, Name: "test-cluster", RegionSlug: "ams3"}

				if diags := setKubeConfig(client.GodoClient(), cluster, d); diags.HasError() {
					t.Fatalf("setKubeConfig returned error: %v", diags)
				}
				if got, want := expirySeconds, fmt.Sprint(tt.wantAPI); got != want {
					t.Errorf("expiry_seconds = %q, expected %q", got, want)
				}
				if got := d.Get("kubeconfig_expire_seconds").(int); got != tt.wantState {
					t.Errorf("kubeconfig_expire_seconds = %d, expected %d", got, tt.wantState)
				}

				if diags := setKubeConfig(client.GodoClient(), cluster, d); diags.HasError() {
					t.Fatalf("setKubeConfig with valid credentials returned error: %v", diags)
				}
				if requests != 1 {
					t.Fatalf("credentials requests with valid credentials = %d, expected 1", requests)
				}

				kubeConfig := d.Get("kube_config").([]interface{})[0].(map[string]interface{})
				kubeConfig["expires_at"] = "2020-01-01T00:00:00Z"
				if err := d.Set("kube_config", []interface{}{kubeConfig}); err != nil {
					t.Fatalf("error expiring kube_config: %s", err)
				}
				if diags := setKubeConfig(client.GodoClient(), cluster, d); diags.HasError() {
					t.Fatalf("setKubeConfig with expired credentials returned error: %v", diags)
				}
				if requests != 2 {
					t.Fatalf("credentials requests after expiry = %d, expected 2", requests)
				}
				if got, want := expirySeconds, fmt.Sprint(tt.wantAPI); got != want {
					t.Errorf("re-mint expiry_seconds = %q, expected %q", got, want)
				}
			})
		}
	}
}

func TestKubernetesClusterReadSSORequired(t *testing.T) {
	t.Parallel()

	for name, kubeConfig := range map[string][]interface{}{
		"no stored credentials": nil,
		"valid stored credentials": {map[string]interface{}{
			"token":      "old-token",
			"expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var credentialsGets atomic.Int32
			client := startSSORequiredClusterAPI(t, &credentialsGets)

			d := schema.TestResourceDataRaw(t, ResourceDigitalOceanKubernetesCluster().Schema, map[string]interface{}{})
			d.SetId(testClusterID)
			if err := d.Set("kube_config", kubeConfig); err != nil {
				t.Fatalf("error setting kube_config: %s", err)
			}

			if diags := resourceDigitalOceanKubernetesClusterRead(context.Background(), d, client); diags.HasError() {
				t.Fatalf("read returned error: %v", diags)
			}

			if n := credentialsGets.Load(); n != 0 {
				t.Errorf("credentials requests = %d, expected 0", n)
			}
			if kc := d.Get("kube_config").([]interface{}); len(kc) != 0 {
				t.Errorf("kube_config = %v, expected it to be empty", kc)
			}
		})
	}
}

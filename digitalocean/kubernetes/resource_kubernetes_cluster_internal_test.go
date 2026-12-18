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
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const testClusterID = "1c2f814e-33f2-4284-9104-6799104ceb0c"

const testClusterToken = "fresh-api-token"

// startClusterAPI serves a cluster and counts credentials requests.
func startClusterAPI(t *testing.T, ssoRequired bool, credentialsGets *atomic.Int32) *config.CombinedConfig {
	t.Helper()

	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	mux.HandleFunc("/v2/kubernetes/clusters/"+testClusterID, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"kubernetes_cluster": {
			"id": %q,
			"name": "test-cluster",
			"region": "ams3",
			"status": {"state": "running"},
			"created_at": "2026-03-20T00:00:00Z",
			"updated_at": "2026-03-20T00:00:00Z",
			"maintenance_policy": {"start_time": "00:00", "day": "any"},
			"sso": {"enabled": %t, "required": %t}
		}}`, testClusterID, ssoRequired, ssoRequired)
	})

	mux.HandleFunc("/v2/kubernetes/clusters/"+testClusterID+"/credentials", func(w http.ResponseWriter, r *http.Request) {
		credentialsGets.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if ssoRequired {
			w.WriteHeader(http.StatusUnprocessableEntity)
			fmt.Fprint(w, `{"id": "unprocessable_entity", "message": "cluster requires SSO, but a token kubeconfig was requested"}`)
			return
		}
		fmt.Fprintf(w, `{"server": "https://test-cluster.k8s.ondigitalocean.com", "certificate_authority_data": "Y2E=", "token": %q, "expires_at": %q}`,
			testClusterToken, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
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

func validKubeConfig() []interface{} {
	return []interface{}{map[string]interface{}{
		"token":      "old-token",
		"expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
	}}
}

func TestKubernetesClusterReadSSORequired(t *testing.T) {
	t.Parallel()

	for name, kubeConfig := range map[string][]interface{}{
		"no stored credentials":    nil,
		"valid stored credentials": validKubeConfig(),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var credentialsGets atomic.Int32
			client := startClusterAPI(t, true, &credentialsGets)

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

func TestKubernetesClusterReadSkipKubeConfig(t *testing.T) {
	t.Parallel()

	for name, kubeConfig := range map[string][]interface{}{
		"no stored credentials":    nil,
		"valid stored credentials": validKubeConfig(),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var credentialsGets atomic.Int32
			client := startClusterAPI(t, false, &credentialsGets)

			d := schema.TestResourceDataRaw(t, ResourceDigitalOceanKubernetesCluster().Schema, map[string]interface{}{
				"skip_kube_config": true,
			})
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

func TestKubernetesClusterReadStoresKubeConfigByDefault(t *testing.T) {
	t.Parallel()

	for name, s := range map[string]map[string]*schema.Schema{
		"resource":    ResourceDigitalOceanKubernetesCluster().Schema,
		"data source": DataSourceDigitalOceanKubernetesCluster().Schema,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var credentialsGets atomic.Int32
			client := startClusterAPI(t, false, &credentialsGets)

			d := schema.TestResourceDataRaw(t, s, map[string]interface{}{})
			d.SetId(testClusterID)

			cluster, _, err := client.GodoClient().Kubernetes.Get(context.Background(), testClusterID)
			if err != nil {
				t.Fatalf("error getting cluster: %s", err)
			}
			if diags := digitaloceanKubernetesClusterRead(client.GodoClient(), cluster, d); diags.HasError() {
				t.Fatalf("read returned error: %v", diags)
			}

			if n := credentialsGets.Load(); n != 1 {
				t.Errorf("credentials requests = %d, expected 1", n)
			}
			if got := d.Get("kube_config.0.token"); got != testClusterToken {
				t.Errorf("kube_config.0.token = %q, expected %q", got, testClusterToken)
			}
		})
	}
}

func TestKubernetesClusterSkipKubeConfigDiff(t *testing.T) {
	t.Parallel()

	r := ResourceDigitalOceanKubernetesCluster()
	base := map[string]interface{}{
		"name":    "test-cluster",
		"region":  "ams3",
		"version": "1.32.2-do.0",
		"node_pool": []interface{}{map[string]interface{}{
			"name":       "default",
			"size":       "s-1vcpu-2gb",
			"node_count": 1,
		}},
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
			t.Parallel()

			state := schema.TestResourceDataRaw(t, r.Schema, withSkip(base, tc.stateSkip))
			state.SetId(testClusterID)
			kubeConfig := []interface{}{}
			if !tc.stateSkip {
				kubeConfig = validKubeConfig()
			}
			if err := state.Set("kube_config", kubeConfig); err != nil {
				t.Fatalf("error setting kube_config: %s", err)
			}

			cfg := terraform.NewResourceConfigRaw(withSkip(base, tc.configSkip))
			diff, err := r.Diff(context.Background(), state.State(), cfg, nil)
			if err != nil {
				t.Fatalf("diff returned error: %s", err)
			}

			computed := false
			if diff != nil {
				for k, a := range diff.Attributes {
					if (k == "kube_config.#" || k == "kube_config") && a.NewComputed {
						computed = true
					}
				}
			}
			if computed != tc.wantComputed {
				t.Errorf("kube_config computed = %t, expected %t", computed, tc.wantComputed)
			}
		})
	}
}

func withSkip(base map[string]interface{}, skip bool) map[string]interface{} {
	m := make(map[string]interface{}, len(base)+1)
	for k, v := range base {
		m[k] = v
	}
	if skip {
		m["skip_kube_config"] = true
	}
	return m
}

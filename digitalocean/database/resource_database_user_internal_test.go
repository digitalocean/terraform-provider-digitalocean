package database

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// startUserAPI serves a PG user whose settings come back as an empty object,
// and rejects updates without settings like the real API.
func startUserAPI(t *testing.T, puts *atomic.Int32) *config.CombinedConfig {
	t.Helper()

	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	mux.HandleFunc("/v2/databases/cluster-id/users/app", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			fmt.Fprint(w, `{"user": {"name": "app", "role": "normal", "password": "secret", "settings": {}}}`)
		case http.MethodPut:
			puts.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"id": "bad_request", "message": "request is missing the following required fields: user_settings"}`)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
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

func TestDatabaseUserUpdateSkipsEmptySettings(t *testing.T) {
	var puts atomic.Int32
	meta := startUserAPI(t, &puts)
	r := ResourceDigitalOceanDatabaseUser()

	state := &terraform.InstanceState{
		ID: "cluster-id/user/app",
		Attributes: map[string]string{
			"id":         "cluster-id/user/app",
			"cluster_id": "cluster-id",
			"name":       "app",
			"role":       "normal",
			"password":   "secret",
			"settings.#": "1",
		},
	}
	cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
		"cluster_id":       "cluster-id",
		"name":             "app",
		"skip_credentials": true,
	})

	diff, err := r.Diff(context.Background(), state, cfg, meta)
	if err != nil {
		t.Fatalf("diff: %s", err)
	}
	if diff == nil || diff.Attributes["settings.#"] == nil {
		t.Fatal("expected the empty settings block to show as a change")
	}

	newState, diags := r.Apply(context.Background(), state, diff, meta)
	if diags.HasError() {
		t.Fatalf("apply: %v", diags)
	}
	if n := puts.Load(); n != 0 {
		t.Errorf("sent %d settings updates, expected none", n)
	}
	if got := newState.Attributes["password"]; got != "" {
		t.Errorf("password = %q, expected it cleared", got)
	}
}

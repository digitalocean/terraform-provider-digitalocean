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

// startUserAPI serves the supplied create response and rejects updates without settings.
func startUserAPI(t *testing.T, puts *atomic.Int32, createResponse string) *config.CombinedConfig {
	t.Helper()

	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	mux.HandleFunc("POST /v2/databases/cluster-id/users", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, createResponse)
	})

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
	meta := startUserAPI(t, &puts, "")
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

func TestDatabaseUserCreateSettings(t *testing.T) {
	const pgResponse = `{"user":{"name":"app","settings":{"pg_allow_replication":false}}}`
	for _, tc := range []struct {
		name      string
		settings  []interface{}
		response  string
		wantACLID string
	}{
		{name: "Postgres defaults", response: pgResponse},
		{name: "MySQL without settings", response: `{"user":{"name":"app","mysql_settings":{"auth_plugin":"caching_sha2_password"}}}`},
		{name: "Explicit empty block", settings: []interface{}{map[string]interface{}{}}, response: pgResponse},
		{
			name:      "Configured Kafka ACL",
			wantACLID: "acl-1",
			settings: []interface{}{map[string]interface{}{
				"acl": []interface{}{map[string]interface{}{"topic": "events", "permission": "consume"}},
			}},
			response: `{"user":{"name":"app","settings":{"acl":[{"id":"acl-1","topic":"events","permission":"consume"}]}}}`,
		},
		{
			name: "Configured OpenSearch ACL",
			settings: []interface{}{map[string]interface{}{
				"opensearch_acl": []interface{}{map[string]interface{}{"index": "events", "permission": "readwrite"}},
			}},
			response: `{"user":{"name":"app","settings":{"opensearch_acl":[{"index":"events","permission":"read_write"}]}}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			meta := startUserAPI(t, new(atomic.Int32), tc.response)
			r := ResourceDigitalOceanDatabaseUser()
			raw := map[string]interface{}{"cluster_id": "cluster-id", "name": "app"}
			if tc.settings != nil {
				raw["settings"] = tc.settings
			}
			cfg := terraform.NewResourceConfigRaw(raw)
			ctx := context.Background()
			diff, err := r.Diff(ctx, nil, cfg, meta)
			if err != nil {
				t.Fatalf("initial diff: %s", err)
			}
			state, diags := r.Apply(ctx, nil, diff, meta)
			if diags.HasError() {
				t.Fatalf("create: %v", diags)
			}
			if got := state.Attributes["settings.0.acl.0.id"]; got != tc.wantACLID {
				t.Errorf("ACL ID = %q, want %q", got, tc.wantACLID)
			}
			state, diags = r.RefreshWithoutUpgrade(ctx, state, meta)
			if diags.HasError() {
				t.Fatalf("refresh: %v", diags)
			}
			diff, err = r.Diff(ctx, state, cfg, meta)
			if err != nil {
				t.Fatalf("post-create diff: %s", err)
			}
			if !diff.Empty() {
				t.Errorf("expected a clean plan after create, got %#v", diff.Attributes)
			}
		})
	}
}

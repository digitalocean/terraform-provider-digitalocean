package database

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

type mockClusterAPI struct {
	mu                     sync.Mutex
	lastCreateBody         map[string]any
	responseReplicationTyp string
	engine                 string
	numNodes               int
}

func (m *mockClusterAPI) getLastCreateBody() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]any, len(m.lastCreateBody))
	for k, v := range m.lastCreateBody {
		out[k] = v
	}
	return out
}

func startMockClusterAPI(t *testing.T, state *mockClusterAPI) *config.CombinedConfig {
	t.Helper()

	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	dbJSON := func() string {
		state.mu.Lock()
		defer state.mu.Unlock()
		engine := state.engine
		if engine == "" {
			engine = "advanced_mysql"
		}
		numNodes := state.numNodes
		if numNodes == 0 {
			numNodes = 2
		}
		replField := ""
		if state.responseReplicationTyp != "" {
			replField = fmt.Sprintf(`, "mysql_replication_type": %q`, state.responseReplicationTyp)
		}
		return fmt.Sprintf(`{
			"id": "cluster-123",
			"name": "test-cluster",
			"engine": %q,
			"version": "8",
			"size": "db-s-2vcpu-4gb",
			"region": "nyc3",
			"num_nodes": %d,
			"status": "online",
			"storage_size_mib": 61440,
			"connection": {"protocol": "mysql", "uri": "mysql://u:p@host:25060/defaultdb", "database": "defaultdb", "host": "host", "port": 25060, "user": "u", "password": "p", "ssl": true},
			"private_connection": {"protocol": "mysql", "uri": "mysql://u:p@priv:25060/defaultdb", "database": "defaultdb", "host": "priv", "port": 25060, "user": "u", "password": "p", "ssl": true},
			"storage_autoscale": {"enabled": false}%s
		}`, engine, numNodes, replField)
	}

	mux.HandleFunc("/v2/databases", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPost:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode create body: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			state.mu.Lock()
			state.lastCreateBody = body
			state.mu.Unlock()
			fmt.Fprintf(w, `{"database": %s}`, dbJSON())
		case http.MethodGet:
			fmt.Fprintf(w, `{"databases": [%s]}`, dbJSON())
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/v2/databases/cluster-123", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		fmt.Fprintf(w, `{"database": %s}`, dbJSON())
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

func useFastClusterPollInterval(t *testing.T) {
	t.Helper()
	prev := databaseClusterPollInterval
	databaseClusterPollInterval = 10 * time.Millisecond
	t.Cleanup(func() {
		databaseClusterPollInterval = prev
	})
}

func TestDatabaseClusterMySQLReplicationType_CreateAndRead(t *testing.T) {
	useFastClusterPollInterval(t)

	t.Run("explicit async sends mysql_replication_type and has no drift", func(t *testing.T) {
		api := &mockClusterAPI{engine: "advanced_mysql", responseReplicationTyp: "async", numNodes: 2}
		meta := startMockClusterAPI(t, api)
		res := ResourceDigitalOceanDatabaseCluster()

		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":                   "test-cluster",
			"engine":                 "advanced_mysql",
			"version":                "8",
			"size":                   "db-s-2vcpu-4gb",
			"region":                 "nyc3",
			"node_count":             2,
			"mysql_replication_type": "async",
		})

		diff, err := res.Diff(context.Background(), nil, cfg, meta)
		if err != nil {
			t.Fatalf("diff: %v", err)
		}

		state, diags := res.Apply(context.Background(), nil, diff, meta)
		if diags.HasError() {
			t.Fatalf("apply: %v", diags)
		}

		if got := api.getLastCreateBody()["mysql_replication_type"]; got != "async" {
			t.Fatalf("POST mysql_replication_type = %v, want %q", got, "async")
		}
		if got := state.Attributes["mysql_replication_type"]; got != "async" {
			t.Fatalf("state mysql_replication_type = %q, want %q", got, "async")
		}

		nextDiff, err := res.Diff(context.Background(), state, cfg, meta)
		if err != nil {
			t.Fatalf("second diff: %v", err)
		}
		if !nextDiff.Empty() {
			t.Fatalf("expected empty diff, got: %v", nextDiff)
		}
	})

	t.Run("omitted on unflipped account omits field from POST and has no drift", func(t *testing.T) {
		api := &mockClusterAPI{engine: "advanced_mysql", responseReplicationTyp: "", numNodes: 2}
		meta := startMockClusterAPI(t, api)
		res := ResourceDigitalOceanDatabaseCluster()

		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":       "test-cluster",
			"engine":     "advanced_mysql",
			"version":    "8",
			"size":       "db-s-2vcpu-4gb",
			"region":     "nyc3",
			"node_count": 2,
		})

		diff, err := res.Diff(context.Background(), nil, cfg, meta)
		if err != nil {
			t.Fatalf("diff: %v", err)
		}

		state, diags := res.Apply(context.Background(), nil, diff, meta)
		if diags.HasError() {
			t.Fatalf("apply: %v", diags)
		}

		if body := api.getLastCreateBody(); func() bool { _, exists := body["mysql_replication_type"]; return exists }() {
			t.Fatalf("expected mysql_replication_type to be omitted from POST body, got %v", body["mysql_replication_type"])
		}
		if got := state.Attributes["mysql_replication_type"]; got != "" {
			t.Fatalf("state mysql_replication_type = %q, want empty", got)
		}

		nextDiff, err := res.Diff(context.Background(), state, cfg, meta)
		if err != nil {
			t.Fatalf("second diff: %v", err)
		}
		if !nextDiff.Empty() {
			t.Fatalf("expected empty diff, got: %v", nextDiff)
		}
	})

	t.Run("omitted on flipped account computes server default without drift", func(t *testing.T) {
		api := &mockClusterAPI{engine: "advanced_mysql", responseReplicationTyp: "group-replication", numNodes: 3}
		meta := startMockClusterAPI(t, api)
		res := ResourceDigitalOceanDatabaseCluster()

		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":       "test-cluster",
			"engine":     "advanced_mysql",
			"version":    "8",
			"size":       "db-s-2vcpu-4gb",
			"region":     "nyc3",
			"node_count": 3,
		})

		diff, err := res.Diff(context.Background(), nil, cfg, meta)
		if err != nil {
			t.Fatalf("diff: %v", err)
		}

		state, diags := res.Apply(context.Background(), nil, diff, meta)
		if diags.HasError() {
			t.Fatalf("apply: %v", diags)
		}

		if body := api.getLastCreateBody(); func() bool { _, exists := body["mysql_replication_type"]; return exists }() {
			t.Fatalf("expected mysql_replication_type to be omitted from POST body, got %v", body["mysql_replication_type"])
		}
		if got := state.Attributes["mysql_replication_type"]; got != "group-replication" {
			t.Fatalf("state mysql_replication_type = %q, want %q", got, "group-replication")
		}

		nextDiff, err := res.Diff(context.Background(), state, cfg, meta)
		if err != nil {
			t.Fatalf("second diff: %v", err)
		}
		if !nextDiff.Empty() {
			t.Fatalf("expected empty diff, got: %v", nextDiff)
		}
	})

	t.Run("changing mysql_replication_type forces new resource", func(t *testing.T) {
		api := &mockClusterAPI{engine: "advanced_mysql", responseReplicationTyp: "async"}
		meta := startMockClusterAPI(t, api)
		res := ResourceDigitalOceanDatabaseCluster()

		state := &terraform.InstanceState{
			ID: "cluster-123",
			Attributes: map[string]string{
				"id":                     "cluster-123",
				"name":                   "test-cluster",
				"engine":                 "advanced_mysql",
				"version":                "8",
				"size":                   "db-s-2vcpu-4gb",
				"region":                 "nyc3",
				"node_count":             "2",
				"mysql_replication_type": "async",
			},
		}
		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":                   "test-cluster",
			"engine":                 "advanced_mysql",
			"version":                "8",
			"size":                   "db-s-2vcpu-4gb",
			"region":                 "nyc3",
			"node_count":             2,
			"mysql_replication_type": "group-replication",
		})

		diff, err := res.Diff(context.Background(), state, cfg, meta)
		if err != nil {
			t.Fatalf("diff: %v", err)
		}
		attrDiff := diff.Attributes["mysql_replication_type"]
		if attrDiff == nil || !attrDiff.RequiresNew {
			t.Fatalf("expected mysql_replication_type change to require new resource, got %+v", attrDiff)
		}
	})
}

func TestDatabaseClusterMySQLReplicationType_Validation(t *testing.T) {
	useFastClusterPollInterval(t)
	res := ResourceDigitalOceanDatabaseCluster()

	t.Run("invalid value rejected", func(t *testing.T) {
		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":                   "test-cluster",
			"engine":                 "advanced_mysql",
			"version":                "8",
			"size":                   "db-s-2vcpu-4gb",
			"region":                 "nyc3",
			"node_count":             2,
			"mysql_replication_type": "semi-sync",
		})
		if diags := res.Validate(cfg); !diags.HasError() {
			t.Fatal("expected validation error for invalid mysql_replication_type")
		}
	})

	t.Run("conflicts with backup_restore", func(t *testing.T) {
		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":                   "test-cluster",
			"engine":                 "advanced_mysql",
			"version":                "8",
			"size":                   "db-s-2vcpu-4gb",
			"region":                 "nyc3",
			"node_count":             2,
			"mysql_replication_type": "async",
			"backup_restore": []interface{}{
				map[string]interface{}{
					"database_name": "source-cluster",
				},
			},
		})
		if diags := res.Validate(cfg); !diags.HasError() {
			t.Fatal("expected ConflictsWith error when both mysql_replication_type and backup_restore are set")
		}
	})

	t.Run("backup_restore without mysql_replication_type succeeds even when API returns computed value", func(t *testing.T) {
		api := &mockClusterAPI{engine: "advanced_mysql", responseReplicationTyp: "group-replication"}
		meta := startMockClusterAPI(t, api)

		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":       "test-cluster",
			"engine":     "advanced_mysql",
			"version":    "8",
			"size":       "db-s-2vcpu-4gb",
			"region":     "nyc3",
			"node_count": 2,
			"backup_restore": []interface{}{
				map[string]interface{}{
					"database_name": "source-cluster",
				},
			},
		})
		if diags := res.Validate(cfg); diags.HasError() {
			t.Fatalf("unexpected validation error: %v", diags)
		}
		diff, err := res.Diff(context.Background(), nil, cfg, meta)
		if err != nil {
			t.Fatalf("diff: %v", err)
		}
		state, diags := res.Apply(context.Background(), nil, diff, meta)
		if diags.HasError() {
			t.Fatalf("apply: %v", diags)
		}
		if got := state.Attributes["mysql_replication_type"]; got != "group-replication" {
			t.Fatalf("state mysql_replication_type = %q, want %q", got, "group-replication")
		}
		if diags := res.Validate(cfg); diags.HasError() {
			t.Fatalf("unexpected validation error after apply: %v", diags)
		}
		nextDiff, err := res.Diff(context.Background(), state, cfg, meta)
		if err != nil {
			t.Fatalf("second diff: %v", err)
		}
		if !nextDiff.Empty() {
			t.Fatalf("expected empty diff, got: %v", nextDiff)
		}
	})

	t.Run("non-advanced_mysql engine rejected in CustomizeDiff", func(t *testing.T) {
		api := &mockClusterAPI{engine: "mysql"}
		meta := startMockClusterAPI(t, api)

		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":                   "test-cluster",
			"engine":                 "mysql",
			"version":                "8",
			"size":                   "db-s-2vcpu-4gb",
			"region":                 "nyc3",
			"node_count":             2,
			"mysql_replication_type": "async",
		})
		_, err := res.Diff(context.Background(), nil, cfg, meta)
		if err == nil || !strings.Contains(err.Error(), "mysql_replication_type is only supported for Advanced MySQL") {
			t.Fatalf("expected Advanced MySQL error, got: %v", err)
		}
	})

	t.Run("switching engine away from advanced_mysql without mysql_replication_type in config succeeds", func(t *testing.T) {
		api := &mockClusterAPI{engine: "mysql"}
		meta := startMockClusterAPI(t, api)

		state := &terraform.InstanceState{
			ID: "cluster-123",
			Attributes: map[string]string{
				"id":                     "cluster-123",
				"name":                   "test-cluster",
				"engine":                 "advanced_mysql",
				"version":                "8",
				"size":                   "db-s-2vcpu-4gb",
				"region":                 "nyc3",
				"node_count":             "2",
				"mysql_replication_type": "async",
			},
		}
		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":       "test-cluster",
			"engine":     "mysql",
			"version":    "8",
			"size":       "db-s-2vcpu-4gb",
			"region":     "nyc3",
			"node_count": 2,
		})
		diff, err := res.Diff(context.Background(), state, cfg, meta)
		if err != nil {
			t.Fatalf("unexpected diff error when switching engine away from advanced_mysql: %v", err)
		}
		if engineDiff := diff.Attributes["engine"]; engineDiff == nil || !engineDiff.RequiresNew {
			t.Fatalf("expected engine change to require new resource, got %+v", engineDiff)
		}
		if replDiff := diff.Attributes["mysql_replication_type"]; replDiff == nil || !replDiff.NewComputed {
			t.Fatalf("expected mysql_replication_type to be marked NewComputed on engine change, got %+v", replDiff)
		}
	})
}

func TestDataSourceDatabaseCluster_MySQLReplicationType(t *testing.T) {
	t.Run("reads mysql_replication_type when present", func(t *testing.T) {
		api := &mockClusterAPI{engine: "advanced_mysql", responseReplicationTyp: "async"}
		meta := startMockClusterAPI(t, api)
		ds := DataSourceDigitalOceanDatabaseCluster()

		d := ds.TestResourceData()
		if err := d.Set("name", "test-cluster"); err != nil {
			t.Fatalf("set name: %v", err)
		}
		diags := dataSourceDigitalOceanDatabaseClusterRead(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("read: %v", diags)
		}
		if got := d.Get("mysql_replication_type"); got != "async" {
			t.Fatalf("mysql_replication_type = %v, want %q", got, "async")
		}
	})

	t.Run("empty when omitted by API for unflipped account", func(t *testing.T) {
		api := &mockClusterAPI{engine: "advanced_mysql", responseReplicationTyp: ""}
		meta := startMockClusterAPI(t, api)
		ds := DataSourceDigitalOceanDatabaseCluster()

		d := ds.TestResourceData()
		if err := d.Set("name", "test-cluster"); err != nil {
			t.Fatalf("set name: %v", err)
		}
		diags := dataSourceDigitalOceanDatabaseClusterRead(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("read: %v", diags)
		}
		if got := d.Get("mysql_replication_type"); got != "" {
			t.Fatalf("mysql_replication_type = %v, want empty", got)
		}
	})
}

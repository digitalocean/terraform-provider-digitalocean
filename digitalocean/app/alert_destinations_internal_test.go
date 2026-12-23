package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// fakeAlertsAPI serves alert destinations only from the alerts endpoints, as the
// App Platform API does: they are not part of the app spec.
type fakeAlertsAPI struct {
	mu        sync.Mutex
	spec      *godo.AppSpec
	alerts    []*godo.AppAlert
	listCalls int
	listFails bool
}

func (api *fakeAlertsAPI) start(t *testing.T) *config.CombinedConfig {
	t.Helper()
	mux := http.NewServeMux()
	app := func() map[string]interface{} {
		return map[string]interface{}{"app": map[string]interface{}{
			"id": "app-1", "spec": api.spec,
			"pending_deployment": map[string]interface{}{"id": "dep-1"},
			"active_deployment":  map[string]interface{}{"id": "dep-1"},
		}}
	}
	mux.HandleFunc("POST /v2/apps", func(w http.ResponseWriter, r *http.Request) {
		var req godo.AppCreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("error decoding request: %s", err)
		}
		api.mu.Lock()
		defer api.mu.Unlock()
		api.spec = req.Spec
		add := func(component string, specs []*godo.AppAlertSpec) {
			for _, s := range specs {
				api.alerts = append(api.alerts, &godo.AppAlert{ID: fmt.Sprintf("alert-%d", len(api.alerts)), ComponentName: component, Spec: s})
			}
		}
		add("", req.Spec.Alerts)
		for _, s := range req.Spec.Services {
			add(s.Name, s.Alerts)
		}
		writeAppJSON(t, w, app())
	})
	mux.HandleFunc("GET /v2/apps/app-1", func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		defer api.mu.Unlock()
		writeAppJSON(t, w, app())
	})
	mux.HandleFunc("GET /v2/apps/app-1/deployments/dep-1", func(w http.ResponseWriter, r *http.Request) {
		writeAppJSON(t, w, map[string]interface{}{"deployment": map[string]interface{}{
			"id": "dep-1", "progress": map[string]interface{}{"steps": []interface{}{}},
		}})
	})
	mux.HandleFunc("GET /v2/apps/app-1/alerts", func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		defer api.mu.Unlock()
		api.listCalls++
		if api.listFails {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		writeAppJSON(t, w, map[string]interface{}{"alerts": api.alerts})
	})
	mux.HandleFunc("/v2/apps/app-1/alerts/{id}/destinations", func(w http.ResponseWriter, r *http.Request) {
		var req godo.AlertDestinationUpdateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("error decoding request: %s", err)
		}
		api.mu.Lock()
		defer api.mu.Unlock()
		for _, a := range api.alerts {
			if a.ID == r.PathValue("id") {
				a.Emails, a.SlackWebhooks = req.Emails, req.SlackWebhooks
				writeAppJSON(t, w, map[string]interface{}{"alert": a})
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	meta, err := (&config.Config{
		Token:            "test-token",
		APIEndpoint:      server.URL,
		HTTPRetryMax:     1,
		HTTPRetryWaitMin: 0.01,
		HTTPRetryWaitMax: 0.01,
	}).Client()
	if err != nil {
		t.Fatalf("error building client: %s", err)
	}
	return meta
}

func alertsAppConfig(destinations bool) map[string]interface{} {
	appAlert := map[string]interface{}{"rule": "DEPLOYMENT_FAILED"}
	cpuAlert := map[string]interface{}{"rule": "CPU_UTILIZATION", "operator": "GREATER_THAN", "window": "FIVE_MINUTES", "value": 85}
	if destinations {
		appAlert["destinations"] = []interface{}{map[string]interface{}{
			"emails": []interface{}{"ops@example.com", "dev@example.com"},
		}}
		cpuAlert["destinations"] = []interface{}{map[string]interface{}{
			"slack_webhooks": []interface{}{map[string]interface{}{"channel": "alerts", "url": "https://hooks.slack.com/services/example"}},
		}}
	}
	return map[string]interface{}{
		"spec": []interface{}{map[string]interface{}{
			"name":   "tf-test",
			"region": "nyc",
			"alert":  []interface{}{appAlert},
			"service": []interface{}{map[string]interface{}{
				"name": "web",
				"image": []interface{}{map[string]interface{}{
					"registry_type": "DOCKER_HUB", "registry": "library", "repository": "nginx", "tag": "latest",
				}},
				"alert": []interface{}{cpuAlert},
			}},
		}},
	}
}

func createAlertsApp(t *testing.T, meta *config.CombinedConfig, cfg map[string]interface{}) *terraform.InstanceState {
	t.Helper()
	interval := appDeploymentPollInterval
	appDeploymentPollInterval = 10 * time.Millisecond
	t.Cleanup(func() { appDeploymentPollInterval = interval })

	ctx := context.Background()
	r := ResourceDigitalOceanApp()
	diff, err := r.SimpleDiff(ctx, nil, terraform.NewResourceConfigRaw(cfg), meta)
	if err != nil {
		t.Fatalf("diff: %s", err)
	}
	state, diags := r.Apply(ctx, nil, diff, meta)
	if diags.HasError() {
		t.Fatalf("apply: %v", diags)
	}
	return state
}

func refreshAndPlan(t *testing.T, meta *config.CombinedConfig, state *terraform.InstanceState, cfg map[string]interface{}) (*terraform.InstanceState, []string) {
	t.Helper()
	ctx := context.Background()
	r := ResourceDigitalOceanApp()
	state, diags := r.RefreshWithoutUpgrade(ctx, state, meta)
	if diags.HasError() {
		t.Fatalf("refresh: %v", diags)
	}
	diff, err := r.SimpleDiff(ctx, state, terraform.NewResourceConfigRaw(cfg), meta)
	if err != nil {
		t.Fatalf("diff: %s", err)
	}
	var changed []string
	if diff != nil {
		for k, a := range diff.Attributes {
			if a.Old != a.New && !a.NewComputed {
				changed = append(changed, fmt.Sprintf("%s: %q => %q", k, a.Old, a.New))
			}
		}
	}
	slices.Sort(changed)
	return state, changed
}

func TestAppAlertDestinationsReadBack(t *testing.T) {
	api := &fakeAlertsAPI{}
	meta := api.start(t)
	cfg := alertsAppConfig(true)

	state := createAlertsApp(t, meta, cfg)
	state, changed := refreshAndPlan(t, meta, state, cfg)
	if len(changed) != 0 {
		t.Fatalf("expected an empty plan, got %v", changed)
	}

	// The order the API returns emails in is not a change.
	slices.Reverse(api.alerts[0].Emails)
	state, changed = refreshAndPlan(t, meta, state, cfg)
	if len(changed) != 0 {
		t.Fatalf("expected an empty plan after reordering, got %v", changed)
	}

	// The documented API response has a component alert without a component name.
	api.alerts[1].ComponentName = ""
	state, changed = refreshAndPlan(t, meta, state, cfg)
	if len(changed) != 0 {
		t.Fatalf("expected an empty plan without a component name, got %v", changed)
	}

	// Destinations changed outside Terraform show up in the plan.
	api.alerts[1].SlackWebhooks[0].Channel = "elsewhere"
	_, changed = refreshAndPlan(t, meta, state, cfg)
	if len(changed) == 0 {
		t.Fatal("expected the changed Slack channel to be planned")
	}
}

func TestAppAlertDestinationsNotReadWhenUnmanaged(t *testing.T) {
	api := &fakeAlertsAPI{}
	meta := api.start(t)
	cfg := alertsAppConfig(false)

	state := createAlertsApp(t, meta, cfg)
	api.alerts[0].Emails = []string{"owner@example.com"}
	_, changed := refreshAndPlan(t, meta, state, cfg)
	if len(changed) != 0 {
		t.Fatalf("expected an empty plan, got %v", changed)
	}
	if api.listCalls != 0 {
		t.Fatalf("expected alerts not to be listed, got %d calls", api.listCalls)
	}
}

func TestAppAlertDestinationsReadError(t *testing.T) {
	api := &fakeAlertsAPI{}
	meta := api.start(t)

	state := createAlertsApp(t, meta, alertsAppConfig(true))
	api.listFails = true
	_, diags := ResourceDigitalOceanApp().RefreshWithoutUpgrade(context.Background(), state, meta)
	if !diags.HasError() {
		t.Fatal("expected an error when alerts cannot be listed")
	}
}

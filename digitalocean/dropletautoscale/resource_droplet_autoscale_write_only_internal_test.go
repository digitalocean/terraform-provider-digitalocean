package dropletautoscale

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/util"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const testUserData = "#cloud-config\nwrite_files:\n- content: secret-token\n"

// fakeAutoscaleAPI echoes the submitted pool back, user data included, as the
// autoscale API does.
type fakeAutoscaleAPI struct {
	mu       sync.Mutex
	requests []map[string]interface{}
	pool     map[string]interface{}
}

func (api *fakeAutoscaleAPI) start(t *testing.T) *config.CombinedConfig {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /v2/droplets/autoscale/pool-1", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("error decoding request: %s", err)
		}
		body["id"] = "pool-1"
		body["status"] = "active"
		api.mu.Lock()
		api.requests = append(api.requests, body)
		api.pool = body
		api.mu.Unlock()
		writeJSON(t, w, map[string]interface{}{"autoscale_pool": body})
	})
	mux.HandleFunc("GET /v2/droplets/autoscale/pool-1", func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		pool := api.pool
		api.mu.Unlock()
		writeJSON(t, w, map[string]interface{}{"autoscale_pool": pool})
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

func writeJSON(t *testing.T, w http.ResponseWriter, body interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Errorf("error encoding response: %s", err)
	}
}

func autoscaleConfig(userData map[string]interface{}) map[string]interface{} {
	template := map[string]interface{}{
		"size":     "s-1vcpu-1gb",
		"region":   "nyc3",
		"image":    "ubuntu-24-04-x64",
		"ssh_keys": []interface{}{"fingerprint"},
	}
	for k, v := range userData {
		template[k] = v
	}
	return map[string]interface{}{
		"name":             "pool",
		"config":           []interface{}{map[string]interface{}{"target_number_instances": 1}},
		"droplet_template": []interface{}{template},
	}
}

// rawAutoscaleConfig builds the raw configuration, which is the only place
// write-only values reach the provider.
func rawAutoscaleConfig(cfg map[string]interface{}, userDataWO string) cty.Value {
	raw := toCty(cfg, ResourceDigitalOceanDropletAutoscale().CoreConfigSchema().ImpliedType())
	if userDataWO == "" {
		return raw
	}
	attrs := raw.AsValueMap()
	template := attrs["droplet_template"].Index(cty.NumberIntVal(0)).AsValueMap()
	template["user_data_wo"] = cty.StringVal(userDataWO)
	attrs["droplet_template"] = cty.ListVal([]cty.Value{cty.ObjectVal(template)})
	return cty.ObjectVal(attrs)
}

func toCty(v interface{}, ty cty.Type) cty.Value {
	if v == nil {
		return cty.NullVal(ty)
	}
	switch {
	case ty.IsObjectType():
		m := v.(map[string]interface{})
		attrs := map[string]cty.Value{}
		for name, attrTy := range ty.AttributeTypes() {
			attrs[name] = toCty(m[name], attrTy)
		}
		return cty.ObjectVal(attrs)
	case ty.IsListType(), ty.IsSetType():
		items := v.([]interface{})
		vals := make([]cty.Value, len(items))
		for i, item := range items {
			vals[i] = toCty(item, ty.ElementType())
		}
		if ty.IsSetType() {
			return cty.SetVal(vals)
		}
		return cty.ListVal(vals)
	case ty == cty.String:
		return cty.StringVal(v.(string))
	case ty == cty.Number:
		return cty.NumberIntVal(int64(v.(int)))
	case ty == cty.Bool:
		return cty.BoolVal(v.(bool))
	}
	panic("unsupported type in test config: " + ty.FriendlyName())
}

// applyAutoscale plans and applies cfg against an existing pool, which goes
// through Update and then Read.
func applyAutoscale(t *testing.T, api *fakeAutoscaleAPI, state *terraform.InstanceState, cfg map[string]interface{}, userDataWO string) *terraform.InstanceState {
	t.Helper()
	meta := api.start(t)
	r := ResourceDigitalOceanDropletAutoscale()
	ctx := context.Background()

	diff, err := r.Diff(ctx, state, terraform.NewResourceConfigRaw(cfg), meta)
	if err != nil {
		t.Fatalf("error planning: %s", err)
	}
	diff.RawConfig = rawAutoscaleConfig(cfg, userDataWO)
	newState, diags := r.Apply(ctx, state, diff, meta)
	if diags.HasError() {
		t.Fatalf("error applying: %v", diags)
	}
	return newState
}

func existingPool() *terraform.InstanceState {
	return &terraform.InstanceState{ID: "pool-1", Attributes: map[string]string{"id": "pool-1"}}
}

func sentUserData(body map[string]interface{}) interface{} {
	return body["droplet_template"].(map[string]interface{})["user_data"]
}

func TestDropletAutoscaleWriteOnlyUserData(t *testing.T) {
	api := &fakeAutoscaleAPI{}

	state := applyAutoscale(t, api, existingPool(), autoscaleConfig(map[string]interface{}{"user_data_wo_version": 1}), testUserData)

	if got := sentUserData(api.requests[0]); got != testUserData {
		t.Errorf("update sent user_data = %v, expected the write-only value", got)
	}
	for k, v := range state.Attributes {
		if strings.Contains(v, "secret-token") {
			t.Errorf("state attribute %s holds the user data", k)
		}
	}
	if got := state.Attributes["droplet_template.0.user_data_wo_version"]; got != "1" {
		t.Errorf("user_data_wo_version = %q, expected 1", got)
	}

	rotated := strings.Replace(testUserData, "secret-token", "secret-token-rotated", 1)
	state = applyAutoscale(t, api, state, autoscaleConfig(map[string]interface{}{"user_data_wo_version": 2}), rotated)

	if len(api.requests) != 2 {
		t.Fatalf("sent %d requests, expected an update after the version change", len(api.requests))
	}
	if got := sentUserData(api.requests[1]); got != rotated {
		t.Errorf("update sent user_data = %v, expected the new write-only value", got)
	}
	for k, v := range state.Attributes {
		if strings.Contains(v, "secret-token") {
			t.Errorf("state attribute %s holds the user data after update", k)
		}
	}
}

func TestDropletAutoscalePlainUserDataStillStored(t *testing.T) {
	api := &fakeAutoscaleAPI{}

	state := applyAutoscale(t, api, existingPool(), autoscaleConfig(map[string]interface{}{"user_data": testUserData}), "")

	if got := sentUserData(api.requests[0]); got != testUserData {
		t.Errorf("update sent user_data = %v, expected the configured value", got)
	}
	if got := state.Attributes["droplet_template.0.user_data"]; got != testUserData {
		t.Errorf("user_data = %q, expected it stored as before", got)
	}
}

func TestDropletAutoscaleUserDataValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		userData   map[string]interface{}
		userDataWO string
		wantErr    string
	}{
		"no user data":          {userData: map[string]interface{}{}},
		"plain user data":       {userData: map[string]interface{}{"user_data": testUserData}},
		"write-only user data":  {userData: map[string]interface{}{"user_data_wo_version": 1}, userDataWO: testUserData},
		"both":                  {userData: map[string]interface{}{"user_data": testUserData, "user_data_wo_version": 1}, userDataWO: testUserData, wantErr: "only one of user_data or user_data_wo"},
		"write-only no version": {userData: map[string]interface{}{}, userDataWO: testUserData, wantErr: "user_data_wo_version is required"},
		"version only":          {userData: map[string]interface{}{"user_data_wo_version": 1}, wantErr: "user_data_wo_version can only be set with user_data_wo"},
	} {
		t.Run(name, func(t *testing.T) {
			err := util.ValidateWriteOnlyFields(rawAutoscaleConfig(autoscaleConfig(tc.userData), tc.userDataWO), dropletAutoscaleWriteOnlyFields)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error = %v, expected %q", err, tc.wantErr)
			}
		})
	}
}

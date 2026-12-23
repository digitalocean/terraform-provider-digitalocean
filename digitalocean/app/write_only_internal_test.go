package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/util"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const (
	testDatadogKey       = "datadog-api-key"
	testLogtailToken     = "logtail-token"
	testOpenSearchSecret = "opensearch-password"
)

// fakeAppAPI echoes the submitted spec back, secrets included, as the App
// Platform API does for log destinations.
type fakeAppAPI struct {
	mu    sync.Mutex
	posts []map[string]interface{}
	puts  []map[string]interface{}
	spec  map[string]interface{}
}

func (api *fakeAppAPI) start(t *testing.T) *config.CombinedConfig {
	t.Helper()
	mux := http.NewServeMux()
	save := func(w http.ResponseWriter, r *http.Request, requests *[]map[string]interface{}) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("error decoding request: %s", err)
		}
		api.mu.Lock()
		*requests = append(*requests, body)
		api.spec = encryptSecretEnvs(body["spec"])
		api.mu.Unlock()
		writeAppJSON(t, w, map[string]interface{}{"app": map[string]interface{}{
			"id": "app-1", "spec": api.spec, "pending_deployment": map[string]interface{}{"id": "dep-1"},
		}})
	}
	mux.HandleFunc("POST /v2/apps", func(w http.ResponseWriter, r *http.Request) { save(w, r, &api.posts) })
	mux.HandleFunc("PUT /v2/apps/app-1", func(w http.ResponseWriter, r *http.Request) { save(w, r, &api.puts) })
	mux.HandleFunc("GET /v2/apps/app-1/deployments/dep-1", func(w http.ResponseWriter, r *http.Request) {
		writeAppJSON(t, w, map[string]interface{}{"deployment": map[string]interface{}{
			"id": "dep-1", "progress": map[string]interface{}{"steps": []interface{}{}},
		}})
	})
	mux.HandleFunc("GET /v2/apps/app-1", func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		spec := api.spec
		api.mu.Unlock()
		writeAppJSON(t, w, map[string]interface{}{"app": map[string]interface{}{
			"id": "app-1", "spec": spec, "active_deployment": map[string]interface{}{"id": "dep-1"},
		}})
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

// encryptSecretEnvs returns a copy of spec with SECRET env values replaced by
// ciphertext, as the App Platform API returns them.
func encryptSecretEnvs(v interface{}) map[string]interface{} {
	b, _ := json.Marshal(v)
	var spec map[string]interface{}
	_ = json.Unmarshal(b, &spec)
	encrypt := func(holder map[string]interface{}) {
		envs, _ := holder["envs"].([]interface{})
		for _, e := range envs {
			env := e.(map[string]interface{})
			if env["type"] == "SECRET" {
				env["value"] = "EV[1:ciphertext-of-" + env["key"].(string) + "]"
			}
		}
	}
	if spec == nil {
		return nil
	}
	encrypt(spec)
	for _, component := range []string{"services", "static_sites", "workers", "jobs", "functions"} {
		items, _ := spec[component].([]interface{})
		for _, c := range items {
			encrypt(c.(map[string]interface{}))
		}
	}
	return spec
}

func writeAppJSON(t *testing.T, w http.ResponseWriter, body interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Errorf("error encoding response: %s", err)
	}
}

// toCty builds a configuration value of type ty, leaving unset attributes null.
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
	case ty.IsListType():
		items := v.([]interface{})
		if len(items) == 0 {
			return cty.ListValEmpty(ty.ElementType())
		}
		vals := make([]cty.Value, len(items))
		for i, item := range items {
			vals[i] = toCty(item, ty.ElementType())
		}
		return cty.ListVal(vals)
	case ty.IsSetType():
		items := v.([]interface{})
		if len(items) == 0 {
			return cty.SetValEmpty(ty.ElementType())
		}
		vals := make([]cty.Value, len(items))
		for i, item := range items {
			vals[i] = toCty(item, ty.ElementType())
		}
		return cty.SetVal(vals)
	case ty == cty.String:
		return cty.StringVal(v.(string))
	case ty == cty.Number:
		return cty.NumberIntVal(int64(v.(int)))
	case ty == cty.Bool:
		return cty.BoolVal(v.(bool))
	}
	panic("unsupported type in test config: " + ty.FriendlyName())
}

// appConfig has a service with Datadog and Logtail destinations and a worker
// with an OpenSearch destination.
func appConfig(datadog, logtail, basicAuth map[string]interface{}) map[string]interface{} {
	image := []interface{}{map[string]interface{}{
		"registry_type": "DOCKER_HUB", "registry": "library", "repository": "nginx", "tag": "latest",
	}}
	return map[string]interface{}{
		"spec": []interface{}{map[string]interface{}{
			"name":   "tf-test",
			"region": "nyc",
			"service": []interface{}{map[string]interface{}{
				"name":  "web",
				"image": image,
				"log_destination": []interface{}{
					map[string]interface{}{"name": "dd", "datadog": []interface{}{datadog}},
					map[string]interface{}{"name": "lt", "logtail": []interface{}{logtail}},
				},
			}},
			"worker": []interface{}{map[string]interface{}{
				"name":  "jobs",
				"image": image,
				"log_destination": []interface{}{
					map[string]interface{}{"name": "os", "open_search": []interface{}{map[string]interface{}{
						"endpoint":   "https://example.com:25060",
						"basic_auth": []interface{}{basicAuth},
					}}},
				},
			}},
		}},
	}
}

func writeOnlyAppConfig(version int) map[string]interface{} {
	return appConfig(
		map[string]interface{}{"api_key_wo_version": version},
		map[string]interface{}{"token": testLogtailToken},
		map[string]interface{}{"user": "admin", "password_wo_version": version},
	)
}

// withWriteOnlyValues adds the write-only values that only reach the provider
// through the raw configuration.
func withWriteOnlyValues(cfg map[string]interface{}) map[string]interface{} {
	spec := cfg["spec"].([]interface{})[0].(map[string]interface{})
	service := spec["service"].([]interface{})[0].(map[string]interface{})
	datadog := service["log_destination"].([]interface{})[0].(map[string]interface{})["datadog"].([]interface{})[0].(map[string]interface{})
	datadog["api_key_wo"] = testDatadogKey
	worker := spec["worker"].([]interface{})[0].(map[string]interface{})
	openSearch := worker["log_destination"].([]interface{})[0].(map[string]interface{})["open_search"].([]interface{})[0].(map[string]interface{})
	openSearch["basic_auth"].([]interface{})[0].(map[string]interface{})["password_wo"] = testOpenSearchSecret
	return cfg
}

type sentSecrets struct{ datadog, logtail, openSearch interface{} }

func secretsInRequest(body map[string]interface{}) sentSecrets {
	spec := body["spec"].(map[string]interface{})
	service := spec["services"].([]interface{})[0].(map[string]interface{})["log_destinations"].([]interface{})
	worker := spec["workers"].([]interface{})[0].(map[string]interface{})["log_destinations"].([]interface{})
	return sentSecrets{
		datadog:    service[0].(map[string]interface{})["datadog"].(map[string]interface{})["api_key"],
		logtail:    service[1].(map[string]interface{})["logtail"].(map[string]interface{})["token"],
		openSearch: worker[0].(map[string]interface{})["open_search"].(map[string]interface{})["basic_auth"].(map[string]interface{})["password"],
	}
}

func assertNoWriteOnlySecretsInState(t *testing.T, state *terraform.InstanceState) {
	t.Helper()
	for k, v := range state.Attributes {
		if strings.Contains(v, testDatadogKey) || strings.Contains(v, testOpenSearchSecret) {
			t.Errorf("state attribute %s holds a write-only secret", k)
		}
	}
}

// applyApp changes the package-wide poll interval, so its callers must not
// run in parallel.
func applyApp(t *testing.T, api *fakeAppAPI, state *terraform.InstanceState, cfg map[string]interface{}) *terraform.InstanceState {
	t.Helper()
	return applyAppWithRawConfig(t, api, state, cfg, withWriteOnlyValues)
}

func applyAppWithRawConfig(t *testing.T, api *fakeAppAPI, state *terraform.InstanceState, cfg map[string]interface{}, raw func(map[string]interface{}) map[string]interface{}) *terraform.InstanceState {
	t.Helper()
	interval := appDeploymentPollInterval
	appDeploymentPollInterval = 10 * time.Millisecond
	t.Cleanup(func() { appDeploymentPollInterval = interval })

	meta := api.start(t)
	r := ResourceDigitalOceanApp()
	ctx := context.Background()

	diff, err := r.Diff(ctx, state, terraform.NewResourceConfigRaw(cfg), meta)
	if err != nil {
		t.Fatalf("error planning: %s", err)
	}
	diff.RawConfig = toCty(raw(cfg), r.CoreConfigSchema().ImpliedType())
	newState, diags := r.Apply(ctx, state, diff, meta)
	if diags.HasError() {
		t.Fatalf("error applying: %v", diags)
	}
	return newState
}

func TestAppCreateSendsWriteOnlyLogDestinationSecrets(t *testing.T) {
	api := &fakeAppAPI{}

	state := applyApp(t, api, nil, writeOnlyAppConfig(1))

	got := secretsInRequest(api.posts[0])
	want := sentSecrets{datadog: testDatadogKey, logtail: testLogtailToken, openSearch: testOpenSearchSecret}
	if got != want {
		t.Errorf("create sent %+v, expected %+v", got, want)
	}
	assertNoWriteOnlySecretsInState(t, state)
	for k, v := range map[string]string{
		"spec.0.service.0.log_destination.0.datadog.0.api_key":                             "",
		"spec.0.service.0.log_destination.0.datadog.0.api_key_wo_version":                  "1",
		"spec.0.service.0.log_destination.1.logtail.0.token":                               testLogtailToken,
		"spec.0.worker.0.log_destination.0.open_search.0.basic_auth.0.password":            "",
		"spec.0.worker.0.log_destination.0.open_search.0.basic_auth.0.password_wo_version": "1",
	} {
		if got := state.Attributes[k]; got != v {
			t.Errorf("%s = %q, expected %q", k, got, v)
		}
	}
}

func TestAppUpdateResendsWriteOnlyLogDestinationSecrets(t *testing.T) {
	api := &fakeAppAPI{}
	state := applyApp(t, api, nil, writeOnlyAppConfig(1))

	state = applyApp(t, api, state, writeOnlyAppConfig(2))

	if len(api.puts) != 1 {
		t.Fatalf("sent %d updates, expected 1", len(api.puts))
	}
	got := secretsInRequest(api.puts[0])
	want := sentSecrets{datadog: testDatadogKey, logtail: testLogtailToken, openSearch: testOpenSearchSecret}
	if got != want {
		t.Errorf("update sent %+v, expected %+v", got, want)
	}
	assertNoWriteOnlySecretsInState(t, state)
	if got := state.Attributes["spec.0.service.0.log_destination.0.datadog.0.api_key_wo_version"]; got != "2" {
		t.Errorf("api_key_wo_version = %q, expected 2", got)
	}
}

func TestAppPlainLogDestinationSecretsStillStored(t *testing.T) {
	api := &fakeAppAPI{}

	state := applyApp(t, api, nil, appConfig(
		map[string]interface{}{"api_key": testDatadogKey},
		map[string]interface{}{"token": testLogtailToken},
		map[string]interface{}{"user": "admin", "password": testOpenSearchSecret},
	))

	for k, v := range map[string]string{
		"spec.0.service.0.log_destination.0.datadog.0.api_key":                  testDatadogKey,
		"spec.0.service.0.log_destination.1.logtail.0.token":                    testLogtailToken,
		"spec.0.worker.0.log_destination.0.open_search.0.basic_auth.0.password": testOpenSearchSecret,
	} {
		if got := state.Attributes[k]; got != v {
			t.Errorf("%s = %q, expected %q as before", k, got, v)
		}
	}
}

func TestAppRefreshKeepsWriteOnlyLogDestinationSecretsOutOfState(t *testing.T) {
	api := &fakeAppAPI{spec: map[string]interface{}{
		"name": "tf-test", "region": "nyc",
		"services": []interface{}{map[string]interface{}{
			"name": "web",
			"log_destinations": []interface{}{
				map[string]interface{}{"name": "dd", "datadog": map[string]interface{}{"api_key": testDatadogKey}},
				map[string]interface{}{"name": "lt", "logtail": map[string]interface{}{"token": testLogtailToken}},
			},
		}},
	}}
	meta := api.start(t)

	cfg := appConfig(map[string]interface{}{"api_key_wo_version": 3}, map[string]interface{}{"token": testLogtailToken}, nil)
	delete(cfg["spec"].([]interface{})[0].(map[string]interface{}), "worker")
	d := schema.TestResourceDataRaw(t, ResourceDigitalOceanApp().Schema, cfg)
	d.SetId("app-1")

	if diags := resourceDigitalOceanAppRead(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("error reading: %v", diags)
	}
	if got := d.Get("spec.0.service.0.log_destination.0.datadog.0.api_key"); got != "" {
		t.Errorf("api_key = %q, expected it kept out of state", got)
	}
	if got := d.Get("spec.0.service.0.log_destination.0.datadog.0.api_key_wo_version"); got != 3 {
		t.Errorf("api_key_wo_version = %v, expected 3", got)
	}
	if got := d.Get("spec.0.service.0.log_destination.1.logtail.0.token"); got != testLogtailToken {
		t.Errorf("token = %q, expected it stored as before", got)
	}
}

func TestAppWriteOnlyValidation(t *testing.T) {
	ty := ResourceDigitalOceanApp().CoreConfigSchema().ImpliedType()

	for name, tc := range map[string]struct {
		cfg     map[string]interface{}
		wantErr string
	}{
		"plain values": {
			cfg: appConfig(map[string]interface{}{"api_key": "x"}, map[string]interface{}{"token": "x"}, map[string]interface{}{"password": "x"}),
		},
		"write-only values": {
			cfg: withWriteOnlyValues(writeOnlyAppConfig(1)),
		},
		"datadog without a key": {
			cfg:     appConfig(map[string]interface{}{"endpoint": "https://example.com"}, map[string]interface{}{"token": "x"}, map[string]interface{}{"password": "x"}),
			wantErr: "spec.0.service.0.log_destination.0.datadog.0: one of api_key or api_key_wo is required",
		},
		"logtail without a token": {
			cfg:     appConfig(map[string]interface{}{"api_key": "x"}, map[string]interface{}{}, map[string]interface{}{"password": "x"}),
			wantErr: "spec.0.service.0.log_destination.1.logtail.0: one of token or token_wo is required",
		},
		"opensearch password is still optional": {
			cfg: appConfig(map[string]interface{}{"api_key": "x"}, map[string]interface{}{"token": "x"}, map[string]interface{}{"user": "admin"}),
		},
		"write-only without version": {
			cfg:     withWriteOnlyValues(appConfig(map[string]interface{}{}, map[string]interface{}{"token": "x"}, map[string]interface{}{})),
			wantErr: "api_key_wo_version is required with api_key_wo",
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := util.ValidateWriteOnlyFields(toCty(tc.cfg, ty), appWriteOnlyFields)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error = %v, expected %q", err, tc.wantErr)
			}
		})
	}
}

func TestAppWriteOnlyFieldsOnEveryComponentWithLogs(t *testing.T) {
	spec := ResourceDigitalOceanApp().Schema["spec"].Elem.(*schema.Resource).Schema
	for _, component := range logDestinationComponentTypes {
		destination := elemSchema(elemSchema(spec, component), "log_destination")
		for block, attr := range map[string]string{"datadog": "api_key_wo", "logtail": "token_wo"} {
			if _, ok := elemSchema(destination, block)[attr]; !ok {
				t.Errorf("%s %s has no %s", component, block, attr)
			}
		}
		if _, ok := elemSchema(elemSchema(destination, "open_search"), "basic_auth")["password_wo"]; !ok {
			t.Errorf("%s open_search has no password_wo", component)
		}
	}
}

func TestAppDataSourceSchemaHasNoWriteOnlyFields(t *testing.T) {
	spec := DataSourceDigitalOceanApp().Schema["spec"].Elem.(*schema.Resource).Schema
	destination := elemSchema(elemSchema(spec, "service"), "log_destination")
	for _, k := range []string{"api_key_wo", "api_key_wo_version"} {
		if _, ok := elemSchema(destination, "datadog")[k]; ok {
			t.Errorf("data source datadog schema has %s", k)
		}
	}
}

package app

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const (
	testAppSecret     = "app-secret-canary"
	testServiceSecret = "service-secret-canary"
)

// secretEnvConfig has an app-level and a service-level secret_env next to
// plain env vars.
func secretEnvConfig(version int) map[string]interface{} {
	return map[string]interface{}{
		"spec": []interface{}{map[string]interface{}{
			"name":       "tf-test",
			"region":     "nyc",
			"env":        []interface{}{map[string]interface{}{"key": "APP_MODE", "value": "prod"}},
			"secret_env": []interface{}{map[string]interface{}{"key": "APP_SECRET", "value_wo_version": version}},
			"service": []interface{}{map[string]interface{}{
				"name": "web",
				"image": []interface{}{map[string]interface{}{
					"registry_type": "DOCKER_HUB", "registry": "library", "repository": "nginx", "tag": "latest",
				}},
				"env": []interface{}{map[string]interface{}{"key": "MODE", "value": "prod"}},
				"secret_env": []interface{}{map[string]interface{}{
					"key": "SVC_SECRET", "value_wo_version": version, "scope": "RUN_TIME",
				}},
			}},
		}},
	}
}

func withSecretEnvValues(cfg map[string]interface{}) map[string]interface{} {
	spec := cfg["spec"].([]interface{})[0].(map[string]interface{})
	spec["secret_env"].([]interface{})[0].(map[string]interface{})["value_wo"] = testAppSecret
	service := spec["service"].([]interface{})[0].(map[string]interface{})
	service["secret_env"].([]interface{})[0].(map[string]interface{})["value_wo"] = testServiceSecret
	return cfg
}

// sentEnvs returns the env vars in a request body, keyed by component name
// ("" for the app) and env key.
func sentEnvs(body map[string]interface{}) map[string]map[string]map[string]interface{} {
	spec := body["spec"].(map[string]interface{})
	byKey := func(holder map[string]interface{}) map[string]map[string]interface{} {
		envs := map[string]map[string]interface{}{}
		items, _ := holder["envs"].([]interface{})
		for _, e := range items {
			env := e.(map[string]interface{})
			envs[env["key"].(string)] = env
		}
		return envs
	}
	return map[string]map[string]map[string]interface{}{
		"":    byKey(spec),
		"web": byKey(spec["services"].([]interface{})[0].(map[string]interface{})),
	}
}

func assertNoSecretEnvValuesInState(t *testing.T, state *terraform.InstanceState) {
	t.Helper()
	for k, v := range state.Attributes {
		if strings.Contains(v, testAppSecret) || strings.Contains(v, testServiceSecret) || strings.Contains(v, "EV[") {
			t.Errorf("state attribute %s holds a secret env value", k)
		}
	}
}

func assertAttributes(t *testing.T, state *terraform.InstanceState, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if got := state.Attributes[k]; got != v {
			t.Errorf("%s = %q, expected %q", k, got, v)
		}
	}
}

func TestAppCreateSendsSecretEnvs(t *testing.T) {
	api := &fakeAppAPI{}

	state := applyAppWithRawConfig(t, api, nil, secretEnvConfig(1), withSecretEnvValues)

	sent := sentEnvs(api.posts[0])
	for _, c := range []struct{ component, key, value, scope string }{
		{"", "APP_SECRET", testAppSecret, "RUN_AND_BUILD_TIME"},
		{"web", "SVC_SECRET", testServiceSecret, "RUN_TIME"},
	} {
		env := sent[c.component][c.key]
		if env == nil || env["value"] != c.value || env["type"] != "SECRET" || env["scope"] != c.scope {
			t.Errorf("create sent %s %s as %v", c.component, c.key, env)
		}
	}
	if sent[""]["APP_MODE"]["value"] != "prod" || sent["web"]["MODE"]["value"] != "prod" {
		t.Errorf("create did not send the plain env vars: %v", sent)
	}

	assertNoSecretEnvValuesInState(t, state)
	assertAttributes(t, state, map[string]string{
		"spec.0.env.#":                                   "1",
		"spec.0.secret_env.#":                            "1",
		"spec.0.secret_env.0.key":                        "APP_SECRET",
		"spec.0.secret_env.0.scope":                      "RUN_AND_BUILD_TIME",
		"spec.0.secret_env.0.value_wo_version":           "1",
		"spec.0.service.0.env.#":                         "1",
		"spec.0.service.0.secret_env.#":                  "1",
		"spec.0.service.0.secret_env.0.key":              "SVC_SECRET",
		"spec.0.service.0.secret_env.0.scope":            "RUN_TIME",
		"spec.0.service.0.secret_env.0.value_wo_version": "1",
	})
}

func TestAppSecretEnvsHaveNoDiffAfterApply(t *testing.T) {
	api := &fakeAppAPI{}
	state := applyAppWithRawConfig(t, api, nil, secretEnvConfig(1), withSecretEnvValues)

	r := ResourceDigitalOceanApp()
	diff, err := r.Diff(context.Background(), state, terraform.NewResourceConfigRaw(secretEnvConfig(1)), api.start(t))
	if err != nil {
		t.Fatalf("error planning: %s", err)
	}
	if diff == nil {
		return
	}
	for k := range diff.Attributes {
		if strings.HasPrefix(k, "spec.") {
			t.Errorf("unchanged config planned a change to %s", k)
		}
	}
}

func TestAppUpdateResendsSecretEnvs(t *testing.T) {
	api := &fakeAppAPI{}
	state := applyAppWithRawConfig(t, api, nil, secretEnvConfig(1), withSecretEnvValues)

	state = applyAppWithRawConfig(t, api, state, secretEnvConfig(2), withSecretEnvValues)

	if len(api.puts) != 1 {
		t.Fatalf("sent %d updates, expected 1", len(api.puts))
	}
	sent := sentEnvs(api.puts[0])
	if sent[""]["APP_SECRET"]["value"] != testAppSecret || sent["web"]["SVC_SECRET"]["value"] != testServiceSecret {
		t.Errorf("update sent %v", sent)
	}
	assertNoSecretEnvValuesInState(t, state)
	assertAttributes(t, state, map[string]string{
		"spec.0.secret_env.0.value_wo_version":           "2",
		"spec.0.service.0.secret_env.0.value_wo_version": "2",
	})
}

func TestAppRefreshDropsSecretEnvMissingFromAPI(t *testing.T) {
	api := &fakeAppAPI{}
	state := applyAppWithRawConfig(t, api, nil, secretEnvConfig(1), withSecretEnvValues)

	service := api.spec["services"].([]interface{})[0].(map[string]interface{})
	service["envs"] = []interface{}{map[string]interface{}{"key": "MODE", "value": "prod"}}

	r := ResourceDigitalOceanApp()
	d := r.Data(state)
	if diags := resourceDigitalOceanAppRead(context.Background(), d, api.start(t)); diags.HasError() {
		t.Fatalf("error reading: %v", diags)
	}
	if got := len(d.Get("spec.0.service.0.secret_env").([]interface{})); got != 0 {
		t.Errorf("service secret_env has %d entries, expected the deleted one dropped", got)
	}
	if got := d.Get("spec.0.secret_env.0.key"); got != "APP_SECRET" {
		t.Errorf("app secret_env key = %v, expected it kept", got)
	}
	if got := d.Get("spec.0.env").(*schema.Set).Len(); got != 1 {
		t.Errorf("app env has %d entries, expected only APP_MODE", got)
	}
}

func TestAppPlainSecretEnvUnchanged(t *testing.T) {
	api := &fakeAppAPI{}
	cfg := secretEnvConfig(1)
	spec := cfg["spec"].([]interface{})[0].(map[string]interface{})
	delete(spec, "secret_env")
	spec["env"] = []interface{}{map[string]interface{}{"key": "APP_SECRET", "value": testAppSecret, "type": "SECRET"}}

	state := applyAppWithRawConfig(t, api, nil, cfg, withServiceSecretEnvValue)

	if got := sentEnvs(api.posts[0])[""]["APP_SECRET"]["value"]; got != testAppSecret {
		t.Errorf("create sent %v, expected the plain value", got)
	}
	assertAttributes(t, state, map[string]string{
		"spec.0.env.#":        "1",
		"spec.0.secret_env.#": "0",
	})
}

func withServiceSecretEnvValue(cfg map[string]interface{}) map[string]interface{} {
	spec := cfg["spec"].([]interface{})[0].(map[string]interface{})
	service := spec["service"].([]interface{})[0].(map[string]interface{})
	service["secret_env"].([]interface{})[0].(map[string]interface{})["value_wo"] = testServiceSecret
	return cfg
}

func TestAppSecretEnvValidation(t *testing.T) {
	ty := ResourceDigitalOceanApp().CoreConfigSchema().ImpliedType()

	if err := validateSecretEnvs(toCty(withSecretEnvValues(secretEnvConfig(1)), ty)); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	cfg := withSecretEnvValues(secretEnvConfig(1))
	service := cfg["spec"].([]interface{})[0].(map[string]interface{})["service"].([]interface{})[0].(map[string]interface{})
	service["env"] = []interface{}{map[string]interface{}{"key": "SVC_SECRET", "value": "x"}}
	err := validateSecretEnvs(toCty(cfg, ty))
	if err == nil || !strings.Contains(err.Error(), `spec.0.service.0: environment variable "SVC_SECRET" is set more than once`) {
		t.Fatalf("error = %v, expected a duplicate key error", err)
	}
}

func TestAppSecretEnvOnEveryComponent(t *testing.T) {
	spec := ResourceDigitalOceanApp().Schema["spec"].Elem.(*schema.Resource).Schema
	if _, ok := spec["secret_env"]; !ok {
		t.Error("app spec has no secret_env")
	}
	for _, component := range envComponentTypes {
		if _, ok := elemSchema(spec, component)["secret_env"]; !ok {
			t.Errorf("%s has no secret_env", component)
		}
	}

	dataSpec := DataSourceDigitalOceanApp().Schema["spec"].Elem.(*schema.Resource).Schema
	if _, ok := dataSpec["secret_env"]; ok {
		t.Error("data source spec has secret_env")
	}
	if _, ok := elemSchema(dataSpec, "service")["secret_env"]; ok {
		t.Error("data source service has secret_env")
	}
}

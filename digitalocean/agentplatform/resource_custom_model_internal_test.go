package agentplatform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// fakeCustomModelAPI records import requests and reports the model ready.
type fakeCustomModelAPI struct {
	mu      sync.Mutex
	imports []map[string]interface{}
}

func (api *fakeCustomModelAPI) start(t *testing.T) *config.CombinedConfig {
	t.Helper()
	model := map[string]interface{}{
		"uuid":        "cm-1",
		"name":        "tf-test",
		"status":      "STATUS_READY",
		"source_type": "SOURCE_TYPE_HUGGINGFACE",
		"source_ref":  map[string]interface{}{"repo_id": "example/gated", "commit_sha": "abc123"},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/gen-ai/custom_models/import", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("error decoding import request: %s", err)
		}
		api.mu.Lock()
		api.imports = append(api.imports, body)
		api.mu.Unlock()
		writeCustomModelJSON(t, w, map[string]interface{}{"model": model})
	})
	mux.HandleFunc("GET /v2/gen-ai/custom_models/cm-1", func(w http.ResponseWriter, r *http.Request) {
		writeCustomModelJSON(t, w, map[string]interface{}{"model": model})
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

func writeCustomModelJSON(t *testing.T, w http.ResponseWriter, body interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Errorf("error encoding response: %s", err)
	}
}

func customModelRawConfig(r *schema.Resource, sourceRef map[string]cty.Value) cty.Value {
	ty := r.CoreConfigSchema().ImpliedType()
	attrs := map[string]cty.Value{}
	for name, attrTy := range ty.AttributeTypes() {
		attrs[name] = cty.NullVal(attrTy)
	}
	attrs["name"] = cty.StringVal("tf-test")
	attrs["source_type"] = cty.StringVal("SOURCE_TYPE_HUGGINGFACE")

	refTy := ty.AttributeType("source_ref").ElementType()
	ref := map[string]cty.Value{}
	for name, attrTy := range refTy.AttributeTypes() {
		ref[name] = cty.NullVal(attrTy)
	}
	for name, v := range sourceRef {
		ref[name] = v
	}
	attrs["source_ref"] = cty.ListVal([]cty.Value{cty.ObjectVal(ref)})
	return cty.ObjectVal(attrs)
}

func applyCustomModel(t *testing.T, sourceRef map[string]interface{}, raw map[string]cty.Value) (*fakeCustomModelAPI, *terraform.InstanceState) {
	t.Helper()
	api := &fakeCustomModelAPI{}
	meta := api.start(t)
	r := ResourceDigitalOceanCustomModel()
	ctx := context.Background()

	diff, err := r.Diff(ctx, nil, terraform.NewResourceConfigRaw(map[string]interface{}{
		"name":        "tf-test",
		"source_type": "SOURCE_TYPE_HUGGINGFACE",
		"source_ref":  []interface{}{sourceRef},
	}), meta)
	if err != nil {
		t.Fatalf("error planning: %s", err)
	}
	diff.RawConfig = customModelRawConfig(r, raw)
	state, diags := r.Apply(ctx, nil, diff, meta)
	if diags.HasError() {
		t.Fatalf("error applying: %v", diags)
	}
	return api, state
}

func TestCustomModelImportSendsWriteOnlyHfToken(t *testing.T) {
	t.Parallel()

	api, state := applyCustomModel(t,
		map[string]interface{}{"repo_id": "example/gated", "access_type": "ACCESS_TYPE_GATED", "hf_token_wo": "hf_write_only"},
		map[string]cty.Value{
			"repo_id":     cty.StringVal("example/gated"),
			"access_type": cty.StringVal("ACCESS_TYPE_GATED"),
			"hf_token_wo": cty.StringVal("hf_write_only"),
		},
	)

	ref, _ := api.imports[0]["source_ref"].(map[string]interface{})
	if got := ref["hf_token"]; got != "hf_write_only" {
		t.Errorf("import sent hf_token = %v, expected the write-only token", got)
	}
	if got := state.Attributes["source_ref.0.hf_token"]; got != "" {
		t.Errorf("source_ref.0.hf_token in state = %q, expected none", got)
	}
}

func TestCustomModelImportStillSendsHfToken(t *testing.T) {
	t.Parallel()

	api, _ := applyCustomModel(t,
		map[string]interface{}{"repo_id": "example/gated", "access_type": "ACCESS_TYPE_GATED", "hf_token": "hf_in_state"},
		map[string]cty.Value{
			"repo_id":     cty.StringVal("example/gated"),
			"access_type": cty.StringVal("ACCESS_TYPE_GATED"),
			"hf_token":    cty.StringVal("hf_in_state"),
		},
	)

	ref, _ := api.imports[0]["source_ref"].(map[string]interface{})
	if got := ref["hf_token"]; got != "hf_in_state" {
		t.Errorf("import sent hf_token = %v, expected the configured token", got)
	}
}

func TestCustomModelHfTokenConflicts(t *testing.T) {
	t.Parallel()

	diags := ResourceDigitalOceanCustomModel().Validate(terraform.NewResourceConfigRaw(map[string]interface{}{
		"name":        "tf-test",
		"source_type": "SOURCE_TYPE_HUGGINGFACE",
		"source_ref": []interface{}{map[string]interface{}{
			"repo_id":     "example/gated",
			"hf_token":    "hf_in_state",
			"hf_token_wo": "hf_write_only",
		}},
	}))
	if !diags.HasError() {
		t.Fatal("expected setting both hf_token and hf_token_wo to be rejected")
	}
}

func TestCustomModelHfTokenWriteOnlyWithoutConfig(t *testing.T) {
	t.Parallel()

	if got := customModelHfTokenWriteOnly(cty.NilVal); got != "" {
		t.Errorf("token = %q, expected none without a configuration", got)
	}
}

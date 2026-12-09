package ads

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const (
	testSecretKey   = "db-creds"
	testSecretPath  = testWorkspacePath + "/secrets/" + testSecretKey
	testSecretValue = "secret_value"
)

func secretGetBody(keys ...string) map[string]interface{} {
	return map[string]interface{}{"data": map[string]interface{}{
		"keys":     keys,
		"metadata": map[string]interface{}{"version": 2, "created_time": "2026-12-01T00:00:00Z"},
	}}
}

// testRawConfig builds the configuration value Terraform sends the provider,
// which is the only place write-only values are visible.
func testRawConfig(r *schema.Resource, attrs map[string]cty.Value) cty.Value {
	values := map[string]cty.Value{}
	for name, ty := range r.CoreConfigSchema().ImpliedType().AttributeTypes() {
		values[name] = cty.NullVal(ty)
	}
	for name, v := range attrs {
		values[name] = v
	}
	return cty.ObjectVal(values)
}

func requireNoValueInDiags(t *testing.T, diags diag.Diagnostics, value string) {
	t.Helper()
	for _, d := range diags {
		if strings.Contains(d.Summary, value) || strings.Contains(d.Detail, value) {
			t.Fatalf("diagnostic contains a secret value: %v", d)
		}
	}
}

func requireNoValueInState(t *testing.T, state *terraform.InstanceState, value string) {
	t.Helper()
	for k, v := range state.Attributes {
		if strings.Contains(v, value) {
			t.Fatalf("state attribute %s contains a secret value", k)
		}
	}
}

// serveSecret answers put, get and delete for one secret, recording the last
// put body and returning the given key names on GET.
func serveSecret(t *testing.T, mux *http.ServeMux, keys []string, putBody *map[string]interface{}) {
	t.Helper()
	mux.HandleFunc("PUT "+testSecretPath, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(putBody); err != nil {
			t.Errorf("error decoding put body: %s", err)
		}
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"data": map[string]interface{}{"version": 2}})
	})
	mux.HandleFunc("GET "+testSecretPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, secretGetBody(keys...))
	})
}

func secretConfig(extra map[string]interface{}) map[string]interface{} {
	cfg := map[string]interface{}{
		"region":       "mem1",
		"workspace_id": testWorkspaceUUID,
		"key":          testSecretKey,
	}
	for k, v := range extra {
		cfg[k] = v
	}
	return cfg
}

func TestResourceDigitalOceanADSWorkspaceSecret_schemaIsValid(t *testing.T) {
	t.Parallel()
	if err := ResourceDigitalOceanADSWorkspaceSecret().InternalValidate(nil, true); err != nil {
		t.Fatalf("schema is invalid: %s", err)
	}
}

func TestResourceDigitalOceanADSWorkspaceSecret_sensitiveFields(t *testing.T) {
	t.Parallel()
	s := ResourceDigitalOceanADSWorkspaceSecret().Schema
	for _, k := range []string{"data", "data_wo"} {
		if !s[k].Sensitive {
			t.Errorf("%s must be Sensitive", k)
		}
	}
	if !s["data_wo"].WriteOnly {
		t.Error("data_wo must be WriteOnly")
	}
}

func TestResourceDigitalOceanADSWorkspaceSecret_data(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mux := http.NewServeMux()
	var put map[string]interface{}
	serveSecret(t, mux, []string{"username", "password"}, &put)
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSWorkspaceSecret()
	cfg := terraform.NewResourceConfigRaw(secretConfig(map[string]interface{}{
		"data": map[string]interface{}{"username": "admin", "password": testSecretValue},
	}))
	diff, err := r.Diff(ctx, nil, cfg, meta)
	if err != nil {
		t.Fatalf("error planning create: %s", err)
	}
	state, diags := r.Apply(ctx, nil, diff, meta)
	requireNoErrors(t, diags)

	wantData := map[string]interface{}{"username": "admin", "password": testSecretValue}
	if !reflect.DeepEqual(put["data"], wantData) {
		t.Errorf("put data = %v, expected %v", put["data"], wantData)
	}
	if state.ID != "mem1,"+testWorkspaceUUID+","+testSecretKey {
		t.Errorf("ID = %q", state.ID)
	}
	d := r.Data(state)
	if got := d.Get("keys").([]interface{}); !reflect.DeepEqual(got, []interface{}{"password", "username"}) {
		t.Errorf("keys = %v, expected sorted key names", got)
	}
	if d.Get("version").(int) != 2 {
		t.Errorf("version = %d, expected 2", d.Get("version").(int))
	}

	state, diags = r.RefreshWithoutUpgrade(ctx, state, meta)
	requireNoErrors(t, diags)
	next, err := r.Diff(ctx, state, cfg, meta)
	if err != nil {
		t.Fatalf("error planning after apply: %s", err)
	}
	if next != nil && !next.Empty() {
		t.Errorf("expected an empty plan after apply, got %v", next.Attributes)
	}
}

func TestResourceDigitalOceanADSWorkspaceSecret_dataWriteOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mux := http.NewServeMux()
	var put map[string]interface{}
	serveSecret(t, mux, []string{"password"}, &put)
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSWorkspaceSecret()
	wo := `{"password":"` + testSecretValue + `"}`
	// Terraform nulls write-only attributes in the planned state; the value
	// reaches the provider only through the raw config.
	raw := secretConfig(map[string]interface{}{"data_wo_version": 1})
	diff, err := r.Diff(ctx, nil, terraform.NewResourceConfigRaw(raw), meta)
	if err != nil {
		t.Fatalf("error planning create: %s", err)
	}
	diff.RawConfig = testRawConfig(r, map[string]cty.Value{
		"region":          cty.StringVal("mem1"),
		"workspace_id":    cty.StringVal(testWorkspaceUUID),
		"key":             cty.StringVal(testSecretKey),
		"data_wo":         cty.StringVal(wo),
		"data_wo_version": cty.NumberIntVal(1),
	})
	state, diags := r.Apply(ctx, nil, diff, meta)
	requireNoErrors(t, diags)

	if !reflect.DeepEqual(put["data"], map[string]interface{}{"password": testSecretValue}) {
		t.Errorf("put data = %v", put["data"])
	}
	requireNoValueInState(t, state, testSecretValue)
}

func TestResourceDigitalOceanADSWorkspaceSecret_dataWriteOnlyInvalid(t *testing.T) {
	t.Parallel()
	for name, wo := range map[string]string{
		"not json":     testSecretValue,
		"not strings":  `{"password":1}`,
		"empty object": `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			mux := http.NewServeMux()
			mux.HandleFunc("PUT "+testSecretPath, func(w http.ResponseWriter, r *http.Request) {
				t.Error("unexpected put for invalid data_wo")
			})
			meta := newTestMeta(t, mux)

			r := ResourceDigitalOceanADSWorkspaceSecret()
			raw := secretConfig(map[string]interface{}{"data_wo": wo, "data_wo_version": 1})
			diff, err := r.Diff(ctx, nil, terraform.NewResourceConfigRaw(raw), meta)
			if err != nil {
				t.Fatalf("error planning create: %s", err)
			}
			diff.RawConfig = testRawConfig(r, map[string]cty.Value{"data_wo": cty.StringVal(wo)})
			_, diags := r.Apply(ctx, nil, diff, meta)
			requireErrorContaining(t, diags, "data_wo must be a non-empty JSON object of string values")
			requireNoValueInDiags(t, diags, testSecretValue)
		})
	}
}

func TestResourceDigitalOceanADSWorkspaceSecret_emptyData(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mux := http.NewServeMux()
	mux.HandleFunc("PUT "+testSecretPath, func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected put for empty data")
	})
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSWorkspaceSecret()
	diff, err := r.Diff(ctx, nil, terraform.NewResourceConfigRaw(secretConfig(map[string]interface{}{
		"data": map[string]interface{}{},
	})), meta)
	if err != nil {
		t.Fatalf("error planning create: %s", err)
	}
	diff.RawConfig = testRawConfig(r, map[string]cty.Value{
		"region":       cty.StringVal("mem1"),
		"workspace_id": cty.StringVal(testWorkspaceUUID),
		"key":          cty.StringVal(testSecretKey),
		"data":         cty.MapValEmpty(cty.String),
	})
	_, diags := r.Apply(ctx, nil, diff, meta)
	requireErrorContaining(t, diags, "data must contain at least one property")
}

func newSecretState(data map[string]string) *terraform.InstanceState {
	attrs := map[string]string{
		"id":           "mem1," + testWorkspaceUUID + "," + testSecretKey,
		"region":       "mem1",
		"workspace_id": testWorkspaceUUID,
		"key":          testSecretKey,
	}
	if data != nil {
		for k, v := range data {
			attrs["data."+k] = v
		}
		attrs["data.%"] = strconv.Itoa(len(data))
	}
	return &terraform.InstanceState{ID: attrs["id"], Attributes: attrs}
}

// applySecretUpdate plans state -> cfg and applies it. rawConfig, when set,
// carries values Terraform only sends there, such as data_wo.
func applySecretUpdate(t *testing.T, mux *http.ServeMux, state *terraform.InstanceState, cfg map[string]interface{}, rawConfig map[string]cty.Value) (*terraform.InstanceState, diag.Diagnostics) {
	t.Helper()
	ctx := context.Background()
	meta := newTestMeta(t, mux)
	r := ResourceDigitalOceanADSWorkspaceSecret()
	diff, err := r.Diff(ctx, state, terraform.NewResourceConfigRaw(cfg), meta)
	if err != nil {
		t.Fatalf("error planning: %s", err)
	}
	if diff == nil || diff.Empty() {
		t.Fatal("expected a non-empty plan")
	}
	if diff.RequiresNew() {
		t.Fatalf("expected an in-place update, got %v", diff.Attributes)
	}
	if rawConfig != nil {
		diff.RawConfig = testRawConfig(r, rawConfig)
	}
	return r.Apply(ctx, state, diff, meta)
}

func TestResourceDigitalOceanADSWorkspaceSecret_updateData(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	var put map[string]interface{}
	serveSecret(t, mux, []string{"password"}, &put)

	state, diags := applySecretUpdate(t, mux, newSecretState(map[string]string{"password": "old_value"}),
		secretConfig(map[string]interface{}{"data": map[string]interface{}{"password": testSecretValue}}), nil)
	requireNoErrors(t, diags)

	if !reflect.DeepEqual(put["data"], map[string]interface{}{"password": testSecretValue}) {
		t.Errorf("put data = %v, expected the new value", put["data"])
	}
	if got := ResourceDigitalOceanADSWorkspaceSecret().Data(state).Get("data").(map[string]interface{}); got["password"] != testSecretValue {
		t.Errorf("data in state = %v, expected the new value", got)
	}
}

func TestResourceDigitalOceanADSWorkspaceSecret_updateWriteOnlyVersion(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	var put map[string]interface{}
	serveSecret(t, mux, []string{"token"}, &put)

	prior := newSecretState(nil)
	prior.Attributes["data_wo_version"] = "1"
	wo := `{"token":"` + testSecretValue + `"}`
	state, diags := applySecretUpdate(t, mux, prior,
		secretConfig(map[string]interface{}{"data_wo_version": 2}),
		map[string]cty.Value{"data_wo": cty.StringVal(wo), "data_wo_version": cty.NumberIntVal(2)})
	requireNoErrors(t, diags)

	if !reflect.DeepEqual(put["data"], map[string]interface{}{"token": testSecretValue}) {
		t.Errorf("put data = %v, expected the value from data_wo", put["data"])
	}
	if state.Attributes["data_wo_version"] != "2" {
		t.Errorf("data_wo_version = %q, expected 2", state.Attributes["data_wo_version"])
	}
	requireNoValueInState(t, state, testSecretValue)
}

func TestResourceDigitalOceanADSWorkspaceSecret_updateDataToWriteOnly(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	var put map[string]interface{}
	serveSecret(t, mux, []string{"password"}, &put)

	wo := `{"password":"new_` + testSecretValue + `"}`
	state, diags := applySecretUpdate(t, mux, newSecretState(map[string]string{"password": testSecretValue}),
		secretConfig(map[string]interface{}{"data_wo_version": 1}),
		map[string]cty.Value{"data_wo": cty.StringVal(wo), "data_wo_version": cty.NumberIntVal(1)})
	requireNoErrors(t, diags)

	if !reflect.DeepEqual(put["data"], map[string]interface{}{"password": "new_" + testSecretValue}) {
		t.Errorf("put data = %v, expected the value from data_wo", put["data"])
	}
	requireNoValueInState(t, state, testSecretValue)
}

func TestResourceDigitalOceanADSWorkspaceSecret_readKeepsDataWhenKeysMatch(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testSecretPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, secretGetBody("password"))
	})
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSWorkspaceSecret()
	state, diags := r.RefreshWithoutUpgrade(context.Background(), newSecretState(map[string]string{"password": testSecretValue}), meta)
	requireNoErrors(t, diags)
	if got := r.Data(state).Get("data").(map[string]interface{}); got["password"] != testSecretValue {
		t.Errorf("data = %v, expected it kept", got)
	}
}

func TestResourceDigitalOceanADSWorkspaceSecret_readClearsDataWhenKeysDrift(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testSecretPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, secretGetBody("password", "token"))
	})
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSWorkspaceSecret()
	state, diags := r.RefreshWithoutUpgrade(context.Background(), newSecretState(map[string]string{"password": testSecretValue}), meta)
	requireNoErrors(t, diags)
	if got := r.Data(state).Get("data").(map[string]interface{}); len(got) != 0 {
		t.Errorf("data = %v, expected it cleared so the next plan puts it again", got)
	}

	cfg := terraform.NewResourceConfigRaw(secretConfig(map[string]interface{}{
		"data": map[string]interface{}{"password": testSecretValue},
	}))
	next, err := r.Diff(context.Background(), state, cfg, meta)
	if err != nil {
		t.Fatalf("error planning: %s", err)
	}
	if next == nil || next.Empty() || next.RequiresNew() {
		t.Fatalf("expected an in-place update, got %v", next)
	}
}

func TestResourceDigitalOceanADSWorkspaceSecret_readNotFound(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testSecretPath, func(w http.ResponseWriter, r *http.Request) {
		writeNotFound(t, w)
	})
	meta := newTestMeta(t, mux)

	state, diags := ResourceDigitalOceanADSWorkspaceSecret().RefreshWithoutUpgrade(context.Background(), newSecretState(nil), meta)
	requireNoErrors(t, diags)
	if state != nil && state.ID != "" {
		t.Errorf("expected the secret to be removed from state, got ID %q", state.ID)
	}
}

func TestResourceDigitalOceanADSWorkspaceSecret_delete(t *testing.T) {
	t.Parallel()
	for name, status := range map[string]int{"deleted": http.StatusNoContent, "already gone": http.StatusNotFound} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mux := http.NewServeMux()
			mux.HandleFunc("DELETE "+testSecretPath, func(w http.ResponseWriter, r *http.Request) {
				if status == http.StatusNotFound {
					writeNotFound(t, w)
					return
				}
				w.WriteHeader(status)
			})
			meta := newTestMeta(t, mux)

			r := ResourceDigitalOceanADSWorkspaceSecret()
			requireNoErrors(t, r.DeleteContext(context.Background(), r.Data(newSecretState(nil)), meta))
		})
	}
}

func TestResourceDigitalOceanADSWorkspaceSecret_deleteError(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE "+testSecretPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusPreconditionFailed, map[string]string{"id": "failed_precondition", "message": "secret is referenced by data flows"})
	})
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSWorkspaceSecret()
	requireErrorContaining(t, r.DeleteContext(context.Background(), r.Data(newSecretState(nil)), meta), "Error deleting ADS workspace secret")
}

func TestResourceDigitalOceanADSWorkspaceSecret_import(t *testing.T) {
	t.Parallel()
	r := ResourceDigitalOceanADSWorkspaceSecret()
	d := r.Data(nil)
	d.SetId("mem1," + testWorkspaceUUID + "," + testSecretKey)
	out, err := r.Importer.StateContext(context.Background(), d, nil)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	got := out[0]
	if got.Get("region") != "mem1" || got.Get("workspace_id") != testWorkspaceUUID || got.Get("key") != testSecretKey {
		t.Errorf("import set region=%v workspace_id=%v key=%v", got.Get("region"), got.Get("workspace_id"), got.Get("key"))
	}
	if v, ok := got.GetOk("data"); ok {
		t.Errorf("import must not invent data, got %v", v)
	}

	for _, id := range []string{testSecretKey, "mem1," + testWorkspaceUUID, "mem1,," + testSecretKey} {
		d := r.Data(nil)
		d.SetId(id)
		if _, err := r.Importer.StateContext(context.Background(), d, nil); err == nil {
			t.Errorf("expected an error for import ID %q", id)
		}
	}
}

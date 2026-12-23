package secrets

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	testRegion      = "nyc3"
	testName        = "db-password"
	testSecretValue = "correct-horse-battery-staple"
)

func newTestResource(t *testing.T, mux *http.ServeMux) *secretResource {
	t.Helper()

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	cfg := &config.Config{
		Token:            "test-token",
		APIEndpoint:      server.URL,
		HTTPRetryMax:     1,
		HTTPRetryWaitMin: 0.01,
		HTTPRetryWaitMax: 0.01,
	}
	meta, err := cfg.Client()
	if err != nil {
		t.Fatalf("error building client: %s", err)
	}
	return &secretResource{client: meta.GodoClient()}
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, body interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Errorf("error encoding response: %s", err)
	}
}

func decodeBody(t *testing.T, r *http.Request) map[string]interface{} {
	t.Helper()
	var body map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Errorf("error decoding request: %s", err)
	}
	return body
}

func conflict(t *testing.T, w http.ResponseWriter) {
	t.Helper()
	writeJSON(t, w, http.StatusConflict, map[string]string{"id": "conflict", "message": "The request could not be completed due to a conflict with the current state of the resource."})
}

func notFound(t *testing.T, w http.ResponseWriter) {
	t.Helper()
	writeJSON(t, w, http.StatusNotFound, map[string]string{"id": "not_found", "message": "The resource you requested could not be found."})
}

func testSchema(t *testing.T) schema.Schema {
	t.Helper()
	var resp resource.SchemaResponse
	(&secretResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func valuesValue(values map[string]string) tftypes.Value {
	elems := make(map[string]tftypes.Value, len(values))
	for k, v := range values {
		elems[k] = tftypes.NewValue(tftypes.String, v)
	}
	return tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, elems)
}

// raw builds an object value for the schema. Attributes that are not given
// are null.
func raw(t *testing.T, s schema.Schema, attrs map[string]tftypes.Value) tftypes.Value {
	t.Helper()
	objType := s.Type().TerraformType(context.Background()).(tftypes.Object)
	vals := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, typ := range objType.AttributeTypes {
		vals[name] = tftypes.NewValue(typ, nil)
	}
	for name, v := range attrs {
		vals[name] = v
	}
	return tftypes.NewValue(objType, vals)
}

func str(v string) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }
func num(v int) tftypes.Value    { return tftypes.NewValue(tftypes.Number, v) }
func unknownStr() tftypes.Value {
	return tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
}
func unknownNum() tftypes.Value {
	return tftypes.NewValue(tftypes.Number, tftypes.UnknownValue)
}

// createPlan is the plan Terraform hands to Create: write-only values are
// already null, and computed attributes are unknown.
func createPlan(t *testing.T, s schema.Schema, woVersion int) tfsdk.Plan {
	return tfsdk.Plan{Schema: s, Raw: raw(t, s, map[string]tftypes.Value{
		"id":                unknownStr(),
		"name":              str(testName),
		"region":            str(testRegion),
		"values_wo_version": num(woVersion),
		"version":           unknownNum(),
		"created_at":        unknownStr(),
		"updated_at":        unknownStr(),
	})}
}

func configWithValues(t *testing.T, s schema.Schema, woVersion int, values map[string]string) tfsdk.Config {
	return tfsdk.Config{Schema: s, Raw: raw(t, s, map[string]tftypes.Value{
		"name":              str(testName),
		"region":            str(testRegion),
		"values_wo":         valuesValue(values),
		"values_wo_version": num(woVersion),
	})}
}

func existingState(t *testing.T, s schema.Schema, woVersion, version int) tfsdk.State {
	return tfsdk.State{Schema: s, Raw: raw(t, s, map[string]tftypes.Value{
		"id":                str(testRegion + "," + testName),
		"name":              str(testName),
		"region":            str(testRegion),
		"values_wo_version": num(woVersion),
		"version":           num(version),
		"created_at":        str("2026-12-01T00:00:00Z"),
		"updated_at":        str("2026-12-01T00:00:00Z"),
	})}
}

func nullState(t *testing.T, s schema.Schema) tfsdk.State {
	objType := s.Type().TerraformType(context.Background()).(tftypes.Object)
	return tfsdk.State{Schema: s, Raw: tftypes.NewValue(objType, nil)}
}

func readModel(t *testing.T, state tfsdk.State) secretModel {
	t.Helper()
	var m secretModel
	if diags := state.Get(context.Background(), &m); diags.HasError() {
		t.Fatalf("reading state: %v", diags)
	}
	return m
}

func requireNoErrors(t *testing.T, diags diag.Diagnostics) {
	t.Helper()
	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
}

func requireErrorContaining(t *testing.T, diags diag.Diagnostics, want string) {
	t.Helper()
	if !diags.HasError() {
		t.Fatalf("expected an error containing %q, got none", want)
	}
	var all []string
	for _, d := range diags.Errors() {
		all = append(all, d.Summary()+" "+d.Detail())
	}
	if joined := strings.Join(all, "\n"); !strings.Contains(joined, want) {
		t.Fatalf("expected an error containing %q, got: %s", want, joined)
	}
}

// requireNoSecretInState is the core guarantee of this resource.
func requireNoSecretInState(t *testing.T, state tfsdk.State) {
	t.Helper()
	if strings.Contains(state.Raw.String(), testSecretValue) {
		t.Fatalf("secret value found in state: %s", state.Raw.String())
	}
	if m := readModel(t, state); !m.ValuesWO.IsNull() {
		t.Fatalf("values_wo must be null in state, got %s", m.ValuesWO)
	}
}

func TestSecretCreate(t *testing.T) {
	var sent map[string]interface{}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/security/secrets", func(w http.ResponseWriter, r *http.Request) {
		sent = decodeBody(t, r)
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"name": testName, "region": testRegion, "version": 1})
	})
	mux.HandleFunc("GET /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{
			"secret": testName, "region": testRegion, "version": 1,
			"values":     map[string]string{"password": testSecretValue},
			"created_at": "2026-12-18T10:00:00Z", "updated_at": "2026-12-18T10:00:00Z",
		})
	})
	r := newTestResource(t, mux)
	s := testSchema(t)

	resp := resource.CreateResponse{State: nullState(t, s)}
	r.Create(context.Background(), resource.CreateRequest{
		Plan:   createPlan(t, s, 1),
		Config: configWithValues(t, s, 1, map[string]string{"password": testSecretValue}),
	}, &resp)
	requireNoErrors(t, resp.Diagnostics)

	if sent["name"] != testName || sent["region"] != testRegion {
		t.Fatalf("unexpected create request: %v", sent)
	}
	values, _ := sent["values"].(map[string]interface{})
	if values["password"] != testSecretValue {
		t.Fatalf("values were not sent to the API: %v", sent)
	}

	got := readModel(t, resp.State)
	if got.ID.ValueString() != testRegion+","+testName {
		t.Fatalf("unexpected id %q", got.ID.ValueString())
	}
	if got.Version.ValueInt64() != 1 {
		t.Fatalf("unexpected version %d", got.Version.ValueInt64())
	}
	if got.CreatedAt.ValueString() != "2026-12-18T10:00:00Z" {
		t.Fatalf("unexpected created_at %q", got.CreatedAt.ValueString())
	}
	requireNoSecretInState(t, resp.State)
}

// Even if a caller hands the resource a plan that contains the secret, it must
// not be written to state.
func TestSecretCreateNeverPersistsValuesEvenIfPlanHasThem(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/security/secrets", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"name": testName, "region": testRegion, "version": 1})
	})
	mux.HandleFunc("GET /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"secret": testName, "region": testRegion, "version": 1})
	})
	r := newTestResource(t, mux)
	s := testSchema(t)

	leaky := tfsdk.Plan{Schema: s, Raw: raw(t, s, map[string]tftypes.Value{
		"id": unknownStr(), "name": str(testName), "region": str(testRegion),
		"values_wo":         valuesValue(map[string]string{"password": testSecretValue}),
		"values_wo_version": num(1), "version": unknownNum(), "created_at": unknownStr(), "updated_at": unknownStr(),
	})}

	resp := resource.CreateResponse{State: nullState(t, s)}
	r.Create(context.Background(), resource.CreateRequest{
		Plan:   leaky,
		Config: configWithValues(t, s, 1, map[string]string{"password": testSecretValue}),
	}, &resp)
	requireNoErrors(t, resp.Diagnostics)
	requireNoSecretInState(t, resp.State)
}

func TestSecretCreateConflictAlreadyExists(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/security/secrets", func(w http.ResponseWriter, r *http.Request) { conflict(t, w) })
	mux.HandleFunc("GET /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"secret": testName, "region": testRegion, "version": 2})
	})
	r := newTestResource(t, mux)
	s := testSchema(t)

	resp := resource.CreateResponse{State: nullState(t, s)}
	r.Create(context.Background(), resource.CreateRequest{
		Plan:   createPlan(t, s, 1),
		Config: configWithValues(t, s, 1, map[string]string{"password": testSecretValue}),
	}, &resp)

	requireErrorContaining(t, resp.Diagnostics, "already exists")
	requireErrorContaining(t, resp.Diagnostics, "terraform import")
	if !resp.State.Raw.IsNull() {
		t.Fatal("state must stay empty when create fails")
	}
}

func TestSecretCreateConflictScheduledForDeletion(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/security/secrets", func(w http.ResponseWriter, r *http.Request) { conflict(t, w) })
	mux.HandleFunc("GET /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{
			"secret": testName, "region": testRegion, "version": 2, "delete_requested_at": "2026-12-17T10:00:00Z",
		})
	})
	r := newTestResource(t, mux)
	s := testSchema(t)

	resp := resource.CreateResponse{State: nullState(t, s)}
	r.Create(context.Background(), resource.CreateRequest{
		Plan:   createPlan(t, s, 1),
		Config: configWithValues(t, s, 1, map[string]string{"password": testSecretValue}),
	}, &resp)

	requireErrorContaining(t, resp.Diagnostics, "scheduled for deletion")
	requireErrorContaining(t, resp.Diagnostics, "does not restore")
	if !resp.State.Raw.IsNull() {
		t.Fatal("state must stay empty when create fails")
	}
}

func TestSecretCreateWithoutValuesInConfig(t *testing.T) {
	r := newTestResource(t, http.NewServeMux())
	s := testSchema(t)

	resp := resource.CreateResponse{State: nullState(t, s)}
	r.Create(context.Background(), resource.CreateRequest{
		Plan:   createPlan(t, s, 1),
		Config: tfsdk.Config{Schema: s, Raw: raw(t, s, map[string]tftypes.Value{"name": str(testName), "region": str(testRegion)})},
	}, &resp)

	requireErrorContaining(t, resp.Diagnostics, "values_wo")
}

// Update must send the server's current version as the check-and-set token,
// not the user's values_wo_version.
func TestSecretUpdateSendsServerVersion(t *testing.T) {
	var sent map[string]interface{}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{
			"secret": testName, "region": testRegion, "version": 3,
			"created_at": "2026-12-01T00:00:00Z", "updated_at": "2026-12-18T10:00:00Z",
		})
	})
	mux.HandleFunc("PUT /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		sent = decodeBody(t, r)
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"name": testName, "region": testRegion, "version": 4})
	})
	r := newTestResource(t, mux)
	s := testSchema(t)

	// State holds server version 1 and values_wo_version 1; the user bumps
	// values_wo_version to 7, while the server is already at version 3.
	plan := tfsdk.Plan{Schema: s, Raw: raw(t, s, map[string]tftypes.Value{
		"id": str(testRegion + "," + testName), "name": str(testName), "region": str(testRegion),
		"values_wo_version": num(7), "version": unknownNum(),
		"created_at": str("2026-12-01T00:00:00Z"), "updated_at": unknownStr(),
	})}
	state := existingState(t, s, 1, 1)

	resp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan:   plan,
		State:  state,
		Config: configWithValues(t, s, 7, map[string]string{"password": testSecretValue}),
	}, &resp)
	requireNoErrors(t, resp.Diagnostics)

	if v, _ := sent["version"].(float64); v != 3 {
		t.Fatalf("expected the server's version 3 as the check-and-set token, sent %v", sent["version"])
	}
	values, _ := sent["values"].(map[string]interface{})
	if values["password"] != testSecretValue {
		t.Fatalf("values were not sent to the API: %v", sent)
	}

	got := readModel(t, resp.State)
	if got.Version.ValueInt64() != 4 {
		t.Fatalf("expected version 4, got %d", got.Version.ValueInt64())
	}
	if got.ValuesWOVersion.ValueInt64() != 7 {
		t.Fatalf("expected values_wo_version 7, got %d", got.ValuesWOVersion.ValueInt64())
	}
	requireNoSecretInState(t, resp.State)
}

// The real API answers a stale version with 400 (an invalid-argument error), so
// the fake does too. 4xx responses are not retried by the HTTP client either, so
// the single PUT checked at the end shows that the provider itself does not
// loop on a rejected write, which would overwrite a concurrent change.
func TestSecretUpdateRejectedWriteIsReportedAndNotRetriedByProvider(t *testing.T) {
	puts := 0

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"secret": testName, "region": testRegion, "version": 3})
	})
	mux.HandleFunc("PUT /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		puts++
		writeJSON(t, w, http.StatusBadRequest, map[string]string{"id": "bad_request", "message": "invalid request"})
	})
	r := newTestResource(t, mux)
	s := testSchema(t)

	plan := tfsdk.Plan{Schema: s, Raw: raw(t, s, map[string]tftypes.Value{
		"id": str(testRegion + "," + testName), "name": str(testName), "region": str(testRegion),
		"values_wo_version": num(2), "version": unknownNum(), "created_at": str("2026-12-01T00:00:00Z"), "updated_at": unknownStr(),
	})}
	state := existingState(t, s, 1, 1)

	resp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan: plan, State: state,
		Config: configWithValues(t, s, 2, map[string]string{"password": testSecretValue}),
	}, &resp)

	requireErrorContaining(t, resp.Diagnostics, "Error updating secret")
	requireErrorContaining(t, resp.Diagnostics, "terraform apply again")
	if puts != 1 {
		t.Fatalf("expected exactly one update attempt, got %d", puts)
	}
}

func TestSecretUpdateOfSoftDeletedSecretFails(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{
			"secret": testName, "region": testRegion, "version": 3, "delete_requested_at": "2026-12-17T10:00:00Z",
		})
	})
	mux.HandleFunc("PUT /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		t.Error("update must not be attempted on a soft-deleted secret")
	})
	r := newTestResource(t, mux)
	s := testSchema(t)

	plan := tfsdk.Plan{Schema: s, Raw: raw(t, s, map[string]tftypes.Value{
		"id": str(testRegion + "," + testName), "name": str(testName), "region": str(testRegion),
		"values_wo_version": num(2), "version": unknownNum(), "created_at": str("2026-12-01T00:00:00Z"), "updated_at": unknownStr(),
	})}
	state := existingState(t, s, 1, 1)

	resp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan: plan, State: state,
		Config: configWithValues(t, s, 2, map[string]string{"password": testSecretValue}),
	}, &resp)

	requireErrorContaining(t, resp.Diagnostics, "scheduled for deletion")
}

// The API returns the values on a read. They must never reach state.
func TestSecretReadDoesNotStoreValues(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{
			"secret": testName, "region": testRegion, "version": 5,
			"values":     map[string]string{"password": testSecretValue},
			"created_at": "2026-12-01T00:00:00Z", "updated_at": "2026-12-18T10:00:00Z",
		})
	})
	r := newTestResource(t, mux)
	s := testSchema(t)

	resp := resource.ReadResponse{State: existingState(t, s, 1, 1)}
	r.Read(context.Background(), resource.ReadRequest{State: existingState(t, s, 1, 1)}, &resp)
	requireNoErrors(t, resp.Diagnostics)

	got := readModel(t, resp.State)
	if got.Version.ValueInt64() != 5 {
		t.Fatalf("expected version 5, got %d", got.Version.ValueInt64())
	}
	if got.UpdatedAt.ValueString() != "2026-12-18T10:00:00Z" {
		t.Fatalf("unexpected updated_at %q", got.UpdatedAt.ValueString())
	}
	requireNoSecretInState(t, resp.State)
}

func TestSecretReadRemovesResourceThatIsGone(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"not found": func(w http.ResponseWriter, r *http.Request) { notFound(t, w) },
		"soft deleted": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusOK, map[string]interface{}{
				"secret": testName, "region": testRegion, "version": 1, "delete_requested_at": "2026-12-17T10:00:00Z",
			})
		},
	}

	for name, handler := range cases {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("GET /v2/security/secrets/{name}", handler)
			r := newTestResource(t, mux)
			s := testSchema(t)

			resp := resource.ReadResponse{State: existingState(t, s, 1, 1)}
			r.Read(context.Background(), resource.ReadRequest{State: existingState(t, s, 1, 1)}, &resp)
			requireNoErrors(t, resp.Diagnostics)

			if !resp.State.Raw.IsNull() {
				t.Fatal("expected the resource to be removed from state")
			}
		})
	}
}

func TestSecretDelete(t *testing.T) {
	cases := map[string]struct {
		handler http.HandlerFunc
		wantErr bool
	}{
		"deleted":           {func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }, false},
		"already gone":      {func(w http.ResponseWriter, r *http.Request) { notFound(t, w) }, false},
		"already scheduled": {func(w http.ResponseWriter, r *http.Request) { conflict(t, w) }, false},
		"unexpected server failure": {func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusBadRequest, map[string]string{"id": "bad_request", "message": "nope"})
		}, true},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("DELETE /v2/security/secrets/{name}", tc.handler)
			r := newTestResource(t, mux)
			s := testSchema(t)

			resp := resource.DeleteResponse{}
			r.Delete(context.Background(), resource.DeleteRequest{State: existingState(t, s, 1, 1)}, &resp)

			if tc.wantErr != resp.Diagnostics.HasError() {
				t.Fatalf("wantErr=%v, diagnostics: %v", tc.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestSecretImportState(t *testing.T) {
	r := &secretResource{}
	s := testSchema(t)

	resp := resource.ImportStateResponse{State: nullState(t, s)}
	// Start from an empty object, as the framework does.
	resp.State.Raw = raw(t, s, nil)
	r.ImportState(context.Background(), resource.ImportStateRequest{ID: testRegion + "," + testName}, &resp)
	requireNoErrors(t, resp.Diagnostics)

	var name, region, id types.String
	resp.State.GetAttribute(context.Background(), path.Root("name"), &name)
	resp.State.GetAttribute(context.Background(), path.Root("region"), &region)
	resp.State.GetAttribute(context.Background(), path.Root("id"), &id)
	if name.ValueString() != testName || region.ValueString() != testRegion || id.ValueString() != testRegion+","+testName {
		t.Fatalf("unexpected imported state: name=%q region=%q id=%q", name, region, id)
	}

	// Names may contain slashes, so only the first comma separates the region.
	resp = resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: raw(t, s, nil)}}
	r.ImportState(context.Background(), resource.ImportStateRequest{ID: "nyc3,team/app/db"}, &resp)
	requireNoErrors(t, resp.Diagnostics)
	resp.State.GetAttribute(context.Background(), path.Root("name"), &name)
	if name.ValueString() != "team/app/db" {
		t.Fatalf("unexpected name %q", name.ValueString())
	}

	for _, bad := range []string{"", "nyc3", ",db", "nyc3,"} {
		resp = resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: raw(t, s, nil)}}
		r.ImportState(context.Background(), resource.ImportStateRequest{ID: bad}, &resp)
		requireErrorContaining(t, resp.Diagnostics, "region,name")
	}
}

func TestSecretValidateConfigRejectsEmptyValues(t *testing.T) {
	r := &secretResource{}
	s := testSchema(t)

	var resp resource.ValidateConfigResponse
	r.ValidateConfig(context.Background(), resource.ValidateConfigRequest{
		Config: configWithValues(t, s, 1, map[string]string{}),
	}, &resp)
	requireErrorContaining(t, resp.Diagnostics, "at least one key")

	resp = resource.ValidateConfigResponse{}
	r.ValidateConfig(context.Background(), resource.ValidateConfigRequest{
		Config: configWithValues(t, s, 1, map[string]string{"k": "v"}),
	}, &resp)
	requireNoErrors(t, resp.Diagnostics)
}

func TestSecretSchemaMarksValuesWriteOnly(t *testing.T) {
	s := testSchema(t)

	attr, ok := s.Attributes["values_wo"].(schema.MapAttribute)
	if !ok {
		t.Fatalf("values_wo has unexpected type %T", s.Attributes["values_wo"])
	}
	if !attr.WriteOnly || !attr.Sensitive || attr.Computed {
		t.Fatalf("values_wo must be write-only and sensitive and not computed: %+v", attr)
	}
	if _, exists := s.Attributes["values"]; exists {
		t.Fatal("there must be no regular values attribute, it would be stored in state")
	}
}

func TestSecretOperationsWithoutClient(t *testing.T) {
	r := &secretResource{}
	s := testSchema(t)

	createResp := resource.CreateResponse{State: nullState(t, s)}
	r.Create(context.Background(), resource.CreateRequest{}, &createResp)
	requireErrorContaining(t, createResp.Diagnostics, "Provider not configured")

	readResp := resource.ReadResponse{State: existingState(t, s, 1, 1)}
	r.Read(context.Background(), resource.ReadRequest{State: existingState(t, s, 1, 1)}, &readResp)
	requireErrorContaining(t, readResp.Diagnostics, "Provider not configured")
}

// A secret name can contain slashes, which must be escaped in the URL path.
func TestScheduledForDeletionDetailEscapesTheRestoreURL(t *testing.T) {
	detail := scheduledForDeletionDetail("team/app/db", "nyc3")

	if !strings.Contains(detail, "/v2/security/secrets/team%2Fapp%2Fdb/restore?region=nyc3") {
		t.Fatalf("restore URL is not escaped: %s", detail)
	}
}

// When the read-back after an update fails, the apply must still succeed, and
// it must not change a value Terraform already planned: created_at is known
// from state, and Terraform rejects a result that differs from the plan.
func TestSecretUpdateKeepsPlannedCreatedAtWhenReadBackFails(t *testing.T) {
	gets := 0

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		gets++
		if gets > 1 {
			notFound(t, w)
			return
		}
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"secret": testName, "region": testRegion, "version": 1})
	})
	mux.HandleFunc("PUT /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"name": testName, "region": testRegion, "version": 2})
	})
	r := newTestResource(t, mux)
	s := testSchema(t)

	plan := tfsdk.Plan{Schema: s, Raw: raw(t, s, map[string]tftypes.Value{
		"id": str(testRegion + "," + testName), "name": str(testName), "region": str(testRegion),
		"values_wo_version": num(2), "version": unknownNum(),
		"created_at": str("2026-12-01T00:00:00Z"), "updated_at": unknownStr(),
	})}
	state := existingState(t, s, 1, 1)

	resp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan: plan, State: state,
		Config: configWithValues(t, s, 2, map[string]string{"password": testSecretValue}),
	}, &resp)

	requireNoErrors(t, resp.Diagnostics)
	if resp.Diagnostics.WarningsCount() == 0 {
		t.Fatal("expected a warning that the timestamps could not be read")
	}

	got := readModel(t, resp.State)
	if got.CreatedAt.ValueString() != "2026-12-01T00:00:00Z" {
		t.Fatalf("created_at was planned as a known value and must not change, got %q", got.CreatedAt)
	}
	if !got.UpdatedAt.IsNull() {
		t.Fatalf("updated_at was unknown and could not be read, so it must be null, got %q", got.UpdatedAt)
	}
	if got.Version.ValueInt64() != 2 {
		t.Fatalf("expected version 2, got %d", got.Version.ValueInt64())
	}
}

// A null element cannot be sent to the API, so it is rejected when the
// configuration is validated, naming the key. An element that is unknown at
// validation time is allowed, because it is known when the secret is written.
func TestSecretValidateConfigRejectsNullElements(t *testing.T) {
	r := &secretResource{}
	s := testSchema(t)
	mapType := tftypes.Map{ElementType: tftypes.String}

	validate := func(elements map[string]tftypes.Value) resource.ValidateConfigResponse {
		var resp resource.ValidateConfigResponse
		r.ValidateConfig(context.Background(), resource.ValidateConfigRequest{
			Config: tfsdk.Config{Schema: s, Raw: raw(t, s, map[string]tftypes.Value{
				"name":              str(testName),
				"region":            str(testRegion),
				"values_wo":         tftypes.NewValue(mapType, elements),
				"values_wo_version": num(1),
			})},
		}, &resp)
		return resp
	}

	resp := validate(map[string]tftypes.Value{"good": str("v"), "bad": tftypes.NewValue(tftypes.String, nil)})
	requireErrorContaining(t, resp.Diagnostics, `"bad" is null`)

	resp = validate(map[string]tftypes.Value{"good": str("v"), "later": unknownStr()})
	requireNoErrors(t, resp.Diagnostics)
}

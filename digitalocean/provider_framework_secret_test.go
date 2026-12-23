package digitalocean

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const secretTestValue = "correct-horse-battery-staple"

func TestProviderServer_secretResourceIsRegisteredAndWriteOnly(t *testing.T) {
	ctx := context.Background()

	providerServer, err := ProviderServer(ctx)
	if err != nil {
		t.Fatalf("err: %s", err)
	}

	resp, err := providerServer().GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	checkNoErrorDiagnostics(t, resp.Diagnostics)

	secret, ok := resp.ResourceSchemas["digitalocean_secret"]
	if !ok {
		t.Fatal("digitalocean_secret resource is not registered")
	}

	var valuesWO *tfprotov5.SchemaAttribute
	for _, attr := range secret.Block.Attributes {
		if attr.Name == "values_wo" {
			valuesWO = attr
		}
		if attr.Name == "values" {
			t.Fatal("digitalocean_secret must not have a regular values attribute, it would be stored in state")
		}
	}
	if valuesWO == nil {
		t.Fatal("digitalocean_secret has no values_wo attribute")
	}
	if !valuesWO.WriteOnly || !valuesWO.Sensitive {
		t.Fatalf("values_wo must be write-only and sensitive: %+v", valuesWO)
	}
}

// TestProviderServer_secretResourceKeepsValuesOutOfPlanAndState drives the
// resource through the same protocol calls Terraform makes, and checks that
// the secret value reaches the API but appears in neither the planned nor the
// resulting state.
func TestProviderServer_secretResourceKeepsValuesOutOfPlanAndState(t *testing.T) {
	ctx := context.Background()

	var (
		mu       sync.Mutex
		sentBody map[string]interface{}
	)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/security/secrets":
			mu.Lock()
			_ = json.NewDecoder(r.Body).Decode(&sentBody)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"name":"db-password","region":"nyc3","version":1}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v2/security/secrets/db-password":
			_, _ = w.Write([]byte(`{"secret":"db-password","region":"nyc3","version":1,"values":{"password":"` + secretTestValue + `"},"created_at":"2026-12-18T10:00:00Z","updated_at":"2026-12-18T10:00:00Z"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"id":"not_found","message":"not found"}`))
		}
	}))
	defer api.Close()

	providerServer, err := ProviderServer(ctx)
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	server := providerServer()

	schemas, err := server.GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("err: %s", err)
	}

	configResp, err := server.ConfigureProvider(ctx, &tfprotov5.ConfigureProviderRequest{
		Config: testDynamicValue(t, schemas.Provider, map[string]tftypes.Value{
			"token":        tftypes.NewValue(tftypes.String, "12345"),
			"api_endpoint": tftypes.NewValue(tftypes.String, api.URL),
		}),
	})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	checkNoErrorDiagnostics(t, configResp.Diagnostics)

	secretSchema := schemas.ResourceSchemas["digitalocean_secret"]
	objType := secretSchema.ValueType().(tftypes.Object)
	valuesType := tftypes.Map{ElementType: tftypes.String}
	values := tftypes.NewValue(valuesType, map[string]tftypes.Value{
		"password": tftypes.NewValue(tftypes.String, secretTestValue),
	})

	config := testDynamicValue(t, secretSchema, map[string]tftypes.Value{
		"name":              tftypes.NewValue(tftypes.String, "db-password"),
		"region":            tftypes.NewValue(tftypes.String, "nyc3"),
		"values_wo":         values,
		"values_wo_version": tftypes.NewValue(tftypes.Number, 1),
	})
	// Terraform core proposes the configured values, with write-only values
	// and computed attributes left unset.
	proposed := testDynamicValue(t, secretSchema, map[string]tftypes.Value{
		"name":              tftypes.NewValue(tftypes.String, "db-password"),
		"region":            tftypes.NewValue(tftypes.String, "nyc3"),
		"values_wo_version": tftypes.NewValue(tftypes.Number, 1),
	})
	prior, err := tfprotov5.NewDynamicValue(objType, tftypes.NewValue(objType, nil))
	if err != nil {
		t.Fatalf("err: %s", err)
	}

	// Terraform 1.11 and later declare support for write-only attributes. The
	// framework rejects a write-only value from a client that does not.
	validateResp, err := server.ValidateResourceTypeConfig(ctx, &tfprotov5.ValidateResourceTypeConfigRequest{
		TypeName:           "digitalocean_secret",
		Config:             config,
		ClientCapabilities: &tfprotov5.ValidateResourceTypeConfigClientCapabilities{WriteOnlyAttributesAllowed: true},
	})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	checkNoErrorDiagnostics(t, validateResp.Diagnostics)

	planResp, err := server.PlanResourceChange(ctx, &tfprotov5.PlanResourceChangeRequest{
		TypeName:         "digitalocean_secret",
		PriorState:       &prior,
		ProposedNewState: proposed,
		Config:           config,
	})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	checkNoErrorDiagnostics(t, planResp.Diagnostics)
	requireNoSecret(t, "planned state", objType, planResp.PlannedState)

	applyResp, err := server.ApplyResourceChange(ctx, &tfprotov5.ApplyResourceChangeRequest{
		TypeName:       "digitalocean_secret",
		PriorState:     &prior,
		PlannedState:   planResp.PlannedState,
		Config:         config,
		PlannedPrivate: planResp.PlannedPrivate,
	})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	checkNoErrorDiagnostics(t, applyResp.Diagnostics)
	requireNoSecret(t, "new state", objType, applyResp.NewState)

	mu.Lock()
	defer mu.Unlock()
	sentValues, _ := sentBody["values"].(map[string]interface{})
	if sentValues["password"] != secretTestValue {
		t.Fatalf("the value never reached the API: %v", sentBody)
	}
}

func requireNoSecret(t *testing.T, label string, objType tftypes.Object, value *tfprotov5.DynamicValue) {
	t.Helper()

	val, err := value.Unmarshal(objType)
	if err != nil {
		t.Fatalf("%s: %s", label, err)
	}
	if strings.Contains(val.String(), secretTestValue) {
		t.Fatalf("secret value found in %s: %s", label, val.String())
	}

	attrs := map[string]tftypes.Value{}
	if err := val.As(&attrs); err != nil {
		t.Fatalf("%s: %s", label, err)
	}
	if !attrs["values_wo"].IsNull() {
		t.Fatalf("values_wo must be null in %s, got %s", label, attrs["values_wo"])
	}
}

func TestProviderServer_secretEphemeralResourceReturnsValues(t *testing.T) {
	ctx := context.Background()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && r.URL.Path == "/v2/security/secrets/db-password" && r.URL.Query().Get("region") == "nyc3" {
			_, _ = w.Write([]byte(`{"secret":"db-password","region":"nyc3","version":3,"values":{"password":"` + secretTestValue + `"}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"id":"not_found","message":"not found"}`))
	}))
	defer api.Close()

	providerServer, err := ProviderServer(ctx)
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	server := providerServer()

	schemas, err := server.GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	checkNoErrorDiagnostics(t, schemas.Diagnostics)

	configResp, err := server.ConfigureProvider(ctx, &tfprotov5.ConfigureProviderRequest{
		Config: testDynamicValue(t, schemas.Provider, map[string]tftypes.Value{
			"token":        tftypes.NewValue(tftypes.String, "12345"),
			"api_endpoint": tftypes.NewValue(tftypes.String, api.URL),
		}),
	})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	checkNoErrorDiagnostics(t, configResp.Diagnostics)

	secretSchema := schemas.EphemeralResourceSchemas["digitalocean_secret"]
	if secretSchema == nil {
		t.Fatal("digitalocean_secret ephemeral resource is not registered")
	}

	openResp, err := server.OpenEphemeralResource(ctx, &tfprotov5.OpenEphemeralResourceRequest{
		TypeName: "digitalocean_secret",
		Config: testDynamicValue(t, secretSchema, map[string]tftypes.Value{
			"name":   tftypes.NewValue(tftypes.String, "db-password"),
			"region": tftypes.NewValue(tftypes.String, "nyc3"),
		}),
	})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	checkNoErrorDiagnostics(t, openResp.Diagnostics)

	result, err := openResp.Result.Unmarshal(secretSchema.ValueType())
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	attrs := map[string]tftypes.Value{}
	if err := result.As(&attrs); err != nil {
		t.Fatalf("err: %s", err)
	}
	values := map[string]tftypes.Value{}
	if err := attrs["values"].As(&values); err != nil {
		t.Fatalf("err: %s", err)
	}
	var password string
	if err := values["password"].As(&password); err != nil {
		t.Fatalf("err: %s", err)
	}
	if password != secretTestValue {
		t.Fatalf("unexpected password %q", password)
	}
}

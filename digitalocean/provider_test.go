package digitalocean

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"

	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestProvider(t *testing.T) {
	if err := Provider().InternalValidate(); err != nil {
		t.Fatalf("err: %s", err)
	}
}

func TestProvider_impl(t *testing.T) {
	var _ *schema.Provider = Provider()
}

func TestProviderServer_schemasMatch(t *testing.T) {
	ctx := context.Background()

	providerServer, err := ProviderServer(ctx)
	if err != nil {
		t.Fatalf("err: %s", err)
	}

	resp, err := providerServer().GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov5.DiagnosticSeverityError {
			t.Errorf("%s: %s", d.Summary, d.Detail)
		}
	}
}

func TestProviderServer_ephemeralResources(t *testing.T) {
	ctx := context.Background()

	providerServer, err := ProviderServer(ctx)
	if err != nil {
		t.Fatalf("err: %s", err)
	}

	resp, err := providerServer().GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov5.DiagnosticSeverityError {
			t.Fatalf("%s: %s", d.Summary, d.Detail)
		}
	}

	for _, name := range []string{
		"digitalocean_kubernetes_cluster_credentials",
		"digitalocean_database_user",
		"digitalocean_database_cluster",
		"digitalocean_database_connection_pool",
		"digitalocean_database_replica",
		"digitalocean_database_metrics_credentials",
		"digitalocean_container_registry_docker_credentials",
		"digitalocean_secret",
	} {
		if _, ok := resp.EphemeralResourceSchemas[name]; !ok {
			t.Fatalf("%s ephemeral resource is not registered", name)
		}
	}
}

func TestProviderServer_ephemeralResourcesUseSDKProviderClient(t *testing.T) {
	ctx := context.Background()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"user":{"name":"app","role":"normal","password":"secret"}}`)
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

	openResp, err := server.OpenEphemeralResource(ctx, &tfprotov5.OpenEphemeralResourceRequest{
		TypeName: "digitalocean_database_user",
		Config: testDynamicValue(t, schemas.EphemeralResourceSchemas["digitalocean_database_user"], map[string]tftypes.Value{
			"cluster_id": tftypes.NewValue(tftypes.String, "cluster-id"),
			"name":       tftypes.NewValue(tftypes.String, "app"),
		}),
	})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	checkNoErrorDiagnostics(t, openResp.Diagnostics)
}

func testDynamicValue(t *testing.T, s *tfprotov5.Schema, values map[string]tftypes.Value) *tfprotov5.DynamicValue {
	t.Helper()

	objectType := s.ValueType().(tftypes.Object)
	attributes := make(map[string]tftypes.Value, len(objectType.AttributeTypes))
	for name, attributeType := range objectType.AttributeTypes {
		attributes[name] = tftypes.NewValue(attributeType, nil)
	}
	for name, value := range values {
		attributes[name] = value
	}

	dynamicValue, err := tfprotov5.NewDynamicValue(objectType, tftypes.NewValue(objectType, attributes))
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	return &dynamicValue
}

func checkNoErrorDiagnostics(t *testing.T, diags []*tfprotov5.Diagnostic) {
	t.Helper()

	for _, d := range diags {
		if d.Severity == tfprotov5.DiagnosticSeverityError {
			t.Fatalf("%s: %s", d.Summary, d.Detail)
		}
	}
}

func TestURLOverride(t *testing.T) {
	customEndpoint := "https://mock-api.internal.example.com/"

	rawProvider := Provider()
	raw := map[string]interface{}{
		"token":        "12345",
		"api_endpoint": customEndpoint,
	}

	diags := rawProvider.Configure(context.Background(), terraform.NewResourceConfigRaw(raw))
	if diags.HasError() {
		t.Fatalf("provider configure failed: %s", diagnosticsToString(diags))
	}

	meta := rawProvider.Meta()
	if meta == nil {
		t.Fatalf("Expected metadata, got nil")
	}

	client := meta.(*config.CombinedConfig).GodoClient()
	if client.BaseURL.String() != customEndpoint {
		t.Fatalf("Expected %s, got %s", customEndpoint, client.BaseURL.String())
	}
}

func TestURLDefault(t *testing.T) {
	rawProvider := Provider()
	raw := map[string]interface{}{
		"token": "12345",
	}

	diags := rawProvider.Configure(context.Background(), terraform.NewResourceConfigRaw(raw))
	if diags.HasError() {
		t.Fatalf("provider configure failed: %s", diagnosticsToString(diags))
	}

	meta := rawProvider.Meta()
	if meta == nil {
		t.Fatal("Expected metadata, got nil")
	}

	client := meta.(*config.CombinedConfig).GodoClient()
	if client.BaseURL.String() != "https://api.digitalocean.com" {
		t.Fatalf("Expected %s, got %s", "https://api.digitalocean.com", client.BaseURL.String())
	}
}

func diagnosticsToString(diags diag.Diagnostics) string {
	diagsAsStrings := make([]string, len(diags))
	for i, diag := range diags {
		diagsAsStrings[i] = diag.Summary
	}

	return strings.Join(diagsAsStrings, "; ")
}

func TestSpaceAPIDefaultEndpoint(t *testing.T) {
	rawProvider := Provider()
	raw := map[string]interface{}{
		"token":             "12345",
		"spaces_access_id":  "abcdef",
		"spaces_secret_key": "xyzzy",
	}

	diags := rawProvider.Configure(context.Background(), terraform.NewResourceConfigRaw(raw))
	if diags.HasError() {
		t.Fatalf("provider configure failed: %s", diagnosticsToString(diags))
	}

	meta := rawProvider.Meta()
	if meta == nil {
		t.Fatalf("Expected metadata, got nil")
	}

	var client *session.Session
	var err error
	client, err = meta.(*config.CombinedConfig).SpacesClient("sfo2")
	if err != nil {
		t.Fatalf("Failed to create Spaces client: %s", err)
	}

	expectedEndpoint := "https://sfo2.digitaloceanspaces.com"
	if *client.Config.Endpoint != expectedEndpoint {
		t.Fatalf("Expected %s, got %s", expectedEndpoint, *client.Config.Endpoint)
	}
}

func TestSpaceAPIEndpointOverride(t *testing.T) {
	customSpacesEndpoint := "https://{{.Region}}.not-digitalocean-domain.com"

	rawProvider := Provider()
	raw := map[string]interface{}{
		"token":             "12345",
		"spaces_endpoint":   customSpacesEndpoint,
		"spaces_access_id":  "abcdef",
		"spaces_secret_key": "xyzzy",
	}

	diags := rawProvider.Configure(context.Background(), terraform.NewResourceConfigRaw(raw))
	if diags.HasError() {
		t.Fatalf("provider configure failed: %s", diagnosticsToString(diags))
	}

	meta := rawProvider.Meta()
	if meta == nil {
		t.Fatal("Expected metadata, got nil")
	}

	var client *session.Session
	var err error
	client, err = meta.(*config.CombinedConfig).SpacesClient("sfo2")
	if err != nil {
		t.Fatalf("Failed to create Spaces client: %s", err)
	}

	expectedEndpoint := "https://sfo2.not-digitalocean-domain.com"
	if *client.Config.Endpoint != expectedEndpoint {
		t.Fatalf("Expected %s, got %s", expectedEndpoint, *client.Config.Endpoint)
	}
}

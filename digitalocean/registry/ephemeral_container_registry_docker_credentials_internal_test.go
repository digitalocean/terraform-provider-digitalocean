package registry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const fakeDockerConfig = `{"auths":{"registry.digitalocean.com":{"auth":"dGVzdDp0b2tlbg=="}}}`

type fakeRegistryAPI struct {
	mu      sync.Mutex
	queries []url.Values
}

func (api *fakeRegistryAPI) start(t *testing.T) *dockerCredentialsEphemeralResource {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/registries/example/docker-credentials", func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		api.queries = append(api.queries, r.URL.Query())
		api.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fakeDockerConfig))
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
	r := &dockerCredentialsEphemeralResource{}
	var resp ephemeral.ConfigureResponse
	r.Configure(context.Background(), ephemeral.ConfigureRequest{ProviderData: meta}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("error configuring: %v", resp.Diagnostics)
	}
	return r
}

func openDockerCredentials(t *testing.T, r *dockerCredentialsEphemeralResource, values map[string]tftypes.Value) (ephemeral.OpenResponse, dockerCredentialsModel) {
	t.Helper()
	ctx := context.Background()
	var schemaResp ephemeral.SchemaResponse
	r.Schema(ctx, ephemeral.SchemaRequest{}, &schemaResp)
	s := schemaResp.Schema
	ty := s.Type().TerraformType(ctx).(tftypes.Object)

	attrs := map[string]tftypes.Value{}
	for name, attrTy := range ty.AttributeTypes {
		attrs[name] = tftypes.NewValue(attrTy, nil)
	}
	for name, v := range values {
		attrs[name] = v
	}

	resp := ephemeral.OpenResponse{Result: tfsdk.EphemeralResultData{Schema: s, Raw: tftypes.NewValue(ty, nil)}}
	r.Open(ctx, ephemeral.OpenRequest{Config: tfsdk.Config{Schema: s, Raw: tftypes.NewValue(ty, attrs)}}, &resp)

	var data dockerCredentialsModel
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.Result.Get(ctx, &data)...)
	}
	return resp, data
}

func TestDockerCredentialsEphemeralResourceDefaults(t *testing.T) {
	t.Parallel()

	api := &fakeRegistryAPI{}
	r := api.start(t)
	resp, data := openDockerCredentials(t, r, map[string]tftypes.Value{
		"registry_name": tftypes.NewValue(tftypes.String, "example"),
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}

	q := api.queries[0]
	if got := q.Get("read_write"); got != "false" {
		t.Errorf("read_write = %q, expected false", got)
	}
	if got := q.Get("expiry_seconds"); got != "3600" {
		t.Errorf("expiry_seconds = %q, expected 3600", got)
	}
	if got := data.DockerCredentials.ValueString(); got != fakeDockerConfig {
		t.Errorf("docker_credentials = %q, expected the API response", got)
	}
	if !data.Write.IsNull() || !data.ExpirySeconds.IsNull() {
		t.Errorf("write = %v, expiry_seconds = %v, expected the unset arguments to stay null", data.Write, data.ExpirySeconds)
	}
	expires, err := time.Parse(time.RFC3339, data.CredentialExpirationTime.ValueString())
	if err != nil {
		t.Fatalf("error parsing credential_expiration_time: %s", err)
	}
	if d := time.Until(expires); d < 59*time.Minute || d > 61*time.Minute {
		t.Errorf("credential_expiration_time is %s away, expected about an hour", d)
	}
}

func TestDockerCredentialsEphemeralResourceWriteAndExpiry(t *testing.T) {
	t.Parallel()

	api := &fakeRegistryAPI{}
	r := api.start(t)
	resp, _ := openDockerCredentials(t, r, map[string]tftypes.Value{
		"registry_name":  tftypes.NewValue(tftypes.String, "example"),
		"write":          tftypes.NewValue(tftypes.Bool, true),
		"expiry_seconds": tftypes.NewValue(tftypes.Number, 600),
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}

	q := api.queries[0]
	if q.Get("read_write") != "true" || q.Get("expiry_seconds") != "600" {
		t.Errorf("query = %v, expected read_write=true and expiry_seconds=600", q)
	}
}

func TestDockerCredentialsEphemeralResourceInvalidExpiry(t *testing.T) {
	t.Parallel()

	for _, v := range []int64{0, expirySecondsDefault + 1} {
		api := &fakeRegistryAPI{}
		r := api.start(t)
		resp, _ := openDockerCredentials(t, r, map[string]tftypes.Value{
			"registry_name":  tftypes.NewValue(tftypes.String, "example"),
			"expiry_seconds": tftypes.NewValue(tftypes.Number, v),
		})
		if !resp.Diagnostics.HasError() {
			t.Errorf("expiry_seconds = %d: expected an error", v)
		}
		if len(api.queries) != 0 {
			t.Errorf("expiry_seconds = %d: expected no API call", v)
		}
	}
}

func TestDockerCredentialsEphemeralResourceOpenWithoutClient(t *testing.T) {
	t.Parallel()

	var resp ephemeral.OpenResponse
	(&dockerCredentialsEphemeralResource{}).Open(context.Background(), ephemeral.OpenRequest{}, &resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error when the provider client is nil")
	}
}

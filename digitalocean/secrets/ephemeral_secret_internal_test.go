package secrets

import (
	"context"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	ephemeralschema "github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func ephemeralTestSchema(t *testing.T) ephemeralschema.Schema {
	t.Helper()
	var resp ephemeral.SchemaResponse
	(&secretEphemeralResource{}).Schema(context.Background(), ephemeral.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

// openSecret runs Open the way the framework does: the result is pre-populated
// from the configuration.
func openSecret(t *testing.T, r *secretEphemeralResource) (*ephemeral.OpenResponse, ephemeralschema.Schema) {
	t.Helper()

	s := ephemeralTestSchema(t)
	objType := s.Type().TerraformType(context.Background()).(tftypes.Object)
	vals := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, typ := range objType.AttributeTypes {
		vals[name] = tftypes.NewValue(typ, nil)
	}
	vals["name"] = str(testName)
	vals["region"] = str(testRegion)
	cfgRaw := tftypes.NewValue(objType, vals)

	resp := &ephemeral.OpenResponse{Result: tfsdk.EphemeralResultData{Schema: s, Raw: cfgRaw}}
	r.Open(context.Background(), ephemeral.OpenRequest{Config: tfsdk.Config{Schema: s, Raw: cfgRaw}}, resp)
	return resp, s
}

func TestSecretEphemeralOpen(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/security/secrets/{name}", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("region"); got != testRegion {
			t.Errorf("expected region %q, got %q", testRegion, got)
		}
		writeJSON(t, w, http.StatusOK, map[string]interface{}{
			"secret": testName, "region": testRegion, "version": 4,
			"values": map[string]string{"username": "app", "password": testSecretValue},
		})
	})
	r := &secretEphemeralResource{client: newTestResource(t, mux).client}

	resp, _ := openSecret(t, r)
	requireNoErrors(t, resp.Diagnostics)

	var got secretEphemeralModel
	requireNoErrors(t, resp.Result.Get(context.Background(), &got))
	if got.Version.ValueInt64() != 4 {
		t.Fatalf("expected version 4, got %d", got.Version.ValueInt64())
	}
	values := map[string]string{}
	requireNoErrors(t, got.Values.ElementsAs(context.Background(), &values, false))
	if values["password"] != testSecretValue || values["username"] != "app" {
		t.Fatalf("unexpected values: %v", values)
	}
}

func TestSecretEphemeralOpenErrors(t *testing.T) {
	cases := map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"not found": {
			handler: func(w http.ResponseWriter, r *http.Request) { notFound(t, w) },
			want:    "Secret not found",
		},
		// The API returns metadata and no values for a soft-deleted secret.
		// That must not become an empty result.
		"soft deleted": {
			handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(t, w, http.StatusOK, map[string]interface{}{
					"secret": testName, "region": testRegion, "version": 2, "delete_requested_at": "2026-12-17T10:00:00Z",
				})
			},
			want: "scheduled for deletion",
		},
		"no values": {
			handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(t, w, http.StatusOK, map[string]interface{}{"secret": testName, "region": testRegion, "version": 2})
			},
			want: "Secret has no values",
		},
		"api failure": {
			handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(t, w, http.StatusBadRequest, map[string]string{"id": "bad_request", "message": "invalid request"})
			},
			want: "Error reading secret",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("GET /v2/security/secrets/{name}", tc.handler)
			r := &secretEphemeralResource{client: newTestResource(t, mux).client}

			resp, _ := openSecret(t, r)
			requireErrorContaining(t, resp.Diagnostics, tc.want)

			var got secretEphemeralModel
			if diags := resp.Result.Get(context.Background(), &got); !diags.HasError() && !got.Values.IsNull() {
				t.Fatalf("no values may be returned on error, got %s", got.Values)
			}
		})
	}
}

func TestSecretEphemeralOpenWithoutClient(t *testing.T) {
	resp, _ := openSecret(t, &secretEphemeralResource{})
	requireErrorContaining(t, resp.Diagnostics, "Provider not configured")
}

func TestSecretEphemeralSchemaValuesAreSensitive(t *testing.T) {
	s := ephemeralTestSchema(t)

	values, ok := s.Attributes["values"].(ephemeralschema.MapAttribute)
	if !ok {
		t.Fatalf("values has unexpected type %T", s.Attributes["values"])
	}
	if !values.Sensitive || !values.Computed {
		t.Fatalf("values must be computed and sensitive: %+v", values)
	}
}

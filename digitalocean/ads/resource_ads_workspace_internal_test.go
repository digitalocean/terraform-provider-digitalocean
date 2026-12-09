package ads

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const (
	testWorkspacesPath = "/v2/data-cloud-platform/mem1/workspaces"
	testWorkspacePath  = testWorkspacesPath + "/" + testWorkspaceUUID
)

func newTestMeta(t *testing.T, mux *http.ServeMux) *config.CombinedConfig {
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
	return meta
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, body interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Errorf("error encoding response: %s", err)
	}
}

func writeNotFound(t *testing.T, w http.ResponseWriter) {
	writeJSON(t, w, http.StatusNotFound, map[string]string{"id": "not_found", "message": "workspace not found"})
}

func workspaceBody(status string) map[string]interface{} {
	return map[string]interface{}{"workspace": map[string]interface{}{
		"uuid":                testWorkspaceUUID,
		"owner_uuid":          "owner-uuid",
		"name":                "analytics",
		"region":              "mem1",
		"status":              status,
		"query_endpoint":      "query.example.com",
		"query_instance_size": "medium",
	}}
}

func newWorkspaceData(t *testing.T, raw map[string]interface{}) *schema.ResourceData {
	t.Helper()
	return schema.TestResourceDataRaw(t, workspaceResourceSchema(), raw)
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
	for _, d := range diags {
		if strings.Contains(d.Summary, want) {
			return
		}
	}
	t.Fatalf("expected an error containing %q, got %v", want, diags)
}

func TestResourceADSWorkspace_schemaIsValid(t *testing.T) {
	t.Parallel()

	if err := ResourceDigitalOceanADSWorkspace().InternalValidate(nil, true); err != nil {
		t.Fatalf("invalid resource schema: %s", err)
	}
}

func TestResourceADSWorkspace_querySizeValidation(t *testing.T) {
	t.Parallel()

	validate := workspaceResourceSchema()["query_instance_size"].ValidateFunc
	for _, ok := range []string{"small", "medium", "large", "xl", "2xl", "max"} {
		if _, errs := validate(ok, "query_instance_size"); len(errs) != 0 {
			t.Errorf("%q should be valid, got %v", ok, errs)
		}
	}
	for _, bad := range []string{"Medium", "huge", " small"} {
		if _, errs := validate(bad, "query_instance_size"); len(errs) == 0 {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestResourceADSWorkspaceCreate_waitsForActive(t *testing.T) {
	t.Parallel()

	var gets atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("error decoding request: %s", err)
		}
		want := map[string]interface{}{"name": "analytics", "query_instance_size": "medium"}
		if len(body) != len(want) || body["name"] != want["name"] || body["query_instance_size"] != want["query_instance_size"] {
			t.Errorf("request body = %v, want %v", body, want)
		}
		writeJSON(t, w, http.StatusOK, workspaceBody(workspaceStatusPending))
	})
	mux.HandleFunc("GET "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		status := workspaceStatusProvisioning
		if gets.Add(1) > 1 {
			status = workspaceStatusActive
		}
		writeJSON(t, w, http.StatusOK, workspaceBody(status))
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceData(t, map[string]interface{}{
		"region":              "mem1",
		"name":                "analytics",
		"query_instance_size": "medium",
	})
	requireNoErrors(t, resourceDigitalOceanADSWorkspaceCreate(context.Background(), d, meta))

	if d.Id() != testWorkspaceUUID {
		t.Errorf("id = %q, want %q", d.Id(), testWorkspaceUUID)
	}
	if got := d.Get("status"); got != workspaceStatusActive {
		t.Errorf("status = %v, want %q", got, workspaceStatusActive)
	}
	if got := d.Get("query_endpoint"); got != "query.example.com" {
		t.Errorf("query_endpoint = %v", got)
	}
	if gets.Load() < 2 {
		t.Errorf("expected the waiter to poll past provisioning, got %d GETs", gets.Load())
	}
}

func TestResourceADSWorkspaceCreate_omitsUnsetOptionalFields(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("POST "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("error decoding request: %s", err)
		}
		if len(body) != 0 {
			t.Errorf("request body = %v, want {}", body)
		}
		writeJSON(t, w, http.StatusOK, workspaceBody(workspaceStatusPending))
	})
	mux.HandleFunc("GET "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceBody(workspaceStatusActive))
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceData(t, map[string]interface{}{"region": "mem1"})
	requireNoErrors(t, resourceDigitalOceanADSWorkspaceCreate(context.Background(), d, meta))
}

func TestResourceADSWorkspaceCreate_failsFastOnErrored(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("POST "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceBody(workspaceStatusPending))
	})
	mux.HandleFunc("GET "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceBody(workspaceStatusErrored))
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceData(t, map[string]interface{}{"region": "mem1"})
	requireErrorContaining(t, resourceDigitalOceanADSWorkspaceCreate(context.Background(), d, meta), "entered errored state")

	if d.Id() != testWorkspaceUUID {
		t.Errorf("id = %q, want %q so Terraform keeps the errored workspace as tainted", d.Id(), testWorkspaceUUID)
	}
}

func TestResourceADSWorkspaceCreate_apiErrorLeavesNoID(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("POST "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusForbidden, map[string]string{
			"id":      "forbidden",
			"message": `query_instance_size "xl" is request-only and not enabled for this account`,
		})
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceData(t, map[string]interface{}{"region": "mem1", "query_instance_size": "xl"})
	requireErrorContaining(t, resourceDigitalOceanADSWorkspaceCreate(context.Background(), d, meta), "request-only")

	if d.Id() != "" {
		t.Errorf("id = %q, want empty so nothing is saved to state", d.Id())
	}
}

func TestResourceADSWorkspaceRead_usesRegionFromState(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceBody(workspaceStatusActive))
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceData(t, map[string]interface{}{"region": "mem1"})
	d.SetId(testWorkspaceUUID)
	requireNoErrors(t, resourceDigitalOceanADSWorkspaceRead(context.Background(), d, meta))

	if got := d.Get("name"); got != "analytics" {
		t.Errorf("name = %v, want analytics", got)
	}
}

func TestResourceADSWorkspaceRead_recordsErrored(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceBody(workspaceStatusErrored))
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceData(t, map[string]interface{}{"region": "mem1"})
	d.SetId(testWorkspaceUUID)
	requireNoErrors(t, resourceDigitalOceanADSWorkspaceRead(context.Background(), d, meta))

	if d.Id() != testWorkspaceUUID {
		t.Errorf("id = %q, want the errored workspace kept in state", d.Id())
	}
	if got := d.Get("status"); got != workspaceStatusErrored {
		t.Errorf("status = %v, want %q", got, workspaceStatusErrored)
	}
}

func TestResourceADSWorkspaceRead_notFoundRemovesFromState(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		writeNotFound(t, w)
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceData(t, map[string]interface{}{"region": "mem1"})
	d.SetId(testWorkspaceUUID)
	requireNoErrors(t, resourceDigitalOceanADSWorkspaceRead(context.Background(), d, meta))

	if d.Id() != "" {
		t.Errorf("id = %q, want empty after a 404", d.Id())
	}
}

func TestResourceADSWorkspaceDelete(t *testing.T) {
	t.Parallel()

	var deletes atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		deletes.Add(1)
		writeJSON(t, w, http.StatusOK, map[string]interface{}{})
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceData(t, map[string]interface{}{"region": "mem1"})
	d.SetId(testWorkspaceUUID)
	requireNoErrors(t, resourceDigitalOceanADSWorkspaceDelete(context.Background(), d, meta))

	if deletes.Load() != 1 {
		t.Errorf("expected exactly one DELETE, got %d", deletes.Load())
	}
}

func TestResourceADSWorkspaceDelete_notFoundIsSuccess(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("DELETE "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		writeNotFound(t, w)
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceData(t, map[string]interface{}{"region": "mem1"})
	d.SetId(testWorkspaceUUID)
	requireNoErrors(t, resourceDigitalOceanADSWorkspaceDelete(context.Background(), d, meta))
}

func TestResourceADSWorkspaceImport(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceBody(workspaceStatusActive))
	})
	meta := newTestMeta(t, mux)

	ctx := context.Background()
	r := ResourceDigitalOceanADSWorkspace()
	imported, err := r.Importer.StateContext(ctx, r.Data(&terraform.InstanceState{ID: "mem1," + testWorkspaceUUID}), meta)
	if err != nil {
		t.Fatalf("error importing: %s", err)
	}
	state, diags := r.RefreshWithoutUpgrade(ctx, imported[0].State(), meta)
	requireNoErrors(t, diags)

	d := r.Data(state)
	if d.Id() != testWorkspaceUUID {
		t.Errorf("id = %q, want %q", d.Id(), testWorkspaceUUID)
	}
	if got := d.Get("region"); got != "mem1" {
		t.Errorf("region = %v, want mem1", got)
	}
	if got := d.Get("name"); got != "analytics" {
		t.Errorf("name = %v, want analytics", got)
	}
}

func TestResourceADSWorkspaceImport_rejectsMalformedID(t *testing.T) {
	t.Parallel()

	r := ResourceDigitalOceanADSWorkspace()
	for _, id := range []string{testWorkspaceUUID, "mem1,", "," + testWorkspaceUUID, "", "mem1," + testWorkspaceUUID + ",extra"} {
		_, err := r.Importer.StateContext(context.Background(), r.Data(&terraform.InstanceState{ID: id}), nil)
		if err == nil || !strings.Contains(err.Error(), "region,uuid") {
			t.Errorf("import ID %q: expected a 'region,uuid' format error, got %v", id, err)
		}
	}
}

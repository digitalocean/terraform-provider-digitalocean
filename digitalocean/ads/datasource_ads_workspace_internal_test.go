package ads

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func newWorkspaceDataSourceData(t *testing.T, raw map[string]interface{}) *schema.ResourceData {
	t.Helper()
	return schema.TestResourceDataRaw(t, DataSourceDigitalOceanADSWorkspace().Schema, raw)
}

func workspaceListBody(names ...string) map[string]interface{} {
	workspaces := make([]interface{}, 0, len(names))
	for i, name := range names {
		ws := workspaceBody(workspaceStatusActive)["workspace"].(map[string]interface{})
		ws["name"] = name
		if i > 0 {
			ws["uuid"] = name + "-uuid"
		}
		workspaces = append(workspaces, ws)
	}
	return map[string]interface{}{"workspaces": workspaces}
}

const testQueryPassword = "secret_value"

func credentialsBody() map[string]interface{} {
	return map[string]interface{}{"user": "reader", "password": testQueryPassword}
}

func requireNoPasswordInDiags(t *testing.T, diags diag.Diagnostics) {
	t.Helper()
	for _, d := range diags {
		if strings.Contains(d.Summary, testQueryPassword) || strings.Contains(d.Detail, testQueryPassword) {
			t.Fatalf("diagnostic contains the query password: %v", d)
		}
	}
}

func TestDataSourceADSWorkspace_schemaIsValid(t *testing.T) {
	t.Parallel()

	if err := DataSourceDigitalOceanADSWorkspace().InternalValidate(nil, false); err != nil {
		t.Fatalf("invalid data source schema: %s", err)
	}
}

func TestDataSourceADSWorkspace_queryCredentialFields(t *testing.T) {
	t.Parallel()

	s := DataSourceDigitalOceanADSWorkspace().Schema
	for _, k := range []string{"query_user", "query_password"} {
		if s[k] == nil || !s[k].Computed || s[k].Optional || s[k].Required {
			t.Errorf("%s must be Computed only", k)
		}
	}
	if !s["query_password"].Sensitive {
		t.Error("query_password must be Sensitive")
	}
	if s["query_user"].Sensitive {
		t.Error("query_user should not be Sensitive")
	}
}

func TestDataSourceADSWorkspace_requiresExactlyOneOfIDAndName(t *testing.T) {
	t.Parallel()

	r := DataSourceDigitalOceanADSWorkspace()
	cases := map[string]map[string]interface{}{
		"neither": {"region": "mem1"},
		"both":    {"region": "mem1", "id": testWorkspaceUUID, "name": "analytics"},
	}
	for name, raw := range cases {
		if diags := r.Validate(terraform.NewResourceConfigRaw(raw)); !diags.HasError() {
			t.Errorf("%s: expected a validation error", name)
		}
	}
	for _, raw := range []map[string]interface{}{
		{"region": "mem1", "id": testWorkspaceUUID},
		{"region": "mem1", "name": "analytics"},
	} {
		if diags := r.Validate(terraform.NewResourceConfigRaw(raw)); diags.HasError() {
			t.Errorf("%v: unexpected validation error: %v", raw, diags)
		}
	}
}

func TestDataSourceADSWorkspace_requiresRegion(t *testing.T) {
	t.Parallel()

	r := DataSourceDigitalOceanADSWorkspace()
	if diags := r.Validate(terraform.NewResourceConfigRaw(map[string]interface{}{"id": testWorkspaceUUID})); !diags.HasError() {
		t.Error("expected a validation error without region")
	}
}

func TestDataSourceADSWorkspaceRead_byID(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceBody(workspaceStatusActive))
	})
	mux.HandleFunc("GET "+testWorkspacePath+"/query/credentials", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, credentialsBody())
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceDataSourceData(t, map[string]interface{}{"region": "mem1", "id": testWorkspaceUUID})
	requireNoErrors(t, dataSourceDigitalOceanADSWorkspaceRead(context.Background(), d, meta))

	if d.Id() != testWorkspaceUUID {
		t.Errorf("id = %q, want %q", d.Id(), testWorkspaceUUID)
	}
	want := map[string]string{
		"region":              "mem1",
		"name":                "analytics",
		"query_instance_size": "medium",
		"status":              "active",
		"query_endpoint":      "query.example.com",
		"owner_uuid":          "owner-uuid",
		"query_user":          "reader",
		"query_password":      testQueryPassword,
	}
	for k, v := range want {
		if got := d.Get(k).(string); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestDataSourceADSWorkspaceRead_notActiveSkipsCredentials(t *testing.T) {
	t.Parallel()

	for _, status := range []string{workspaceStatusPending, workspaceStatusProvisioning, workspaceStatusErrored} {
		t.Run(status, func(t *testing.T) {
			var credCalls atomic.Int32
			mux := http.NewServeMux()
			mux.HandleFunc("GET "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
				writeJSON(t, w, http.StatusOK, workspaceBody(status))
			})
			mux.HandleFunc("GET "+testWorkspacePath+"/query/credentials", func(w http.ResponseWriter, r *http.Request) {
				credCalls.Add(1)
				writeJSON(t, w, http.StatusOK, credentialsBody())
			})
			meta := newTestMeta(t, mux)

			d := newWorkspaceDataSourceData(t, map[string]interface{}{"region": "mem1", "id": testWorkspaceUUID})
			requireNoErrors(t, dataSourceDigitalOceanADSWorkspaceRead(context.Background(), d, meta))

			if credCalls.Load() != 0 {
				t.Errorf("expected no credentials call, got %d", credCalls.Load())
			}
			if got := d.Get("status"); got != status {
				t.Errorf("status = %v, want %q", got, status)
			}
			for _, k := range []string{"query_user", "query_password"} {
				if got := d.Get(k).(string); got != "" {
					t.Errorf("%s = %q, want empty", k, got)
				}
			}
		})
	}
}

func TestDataSourceADSWorkspaceRead_credentialsErrorFailsRead(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceBody(workspaceStatusActive))
	})
	mux.HandleFunc("GET "+testWorkspacePath+"/query/credentials", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusInternalServerError, map[string]string{"id": "server_error", "message": "reading query credentials: unavailable"})
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceDataSourceData(t, map[string]interface{}{"region": "mem1", "id": testWorkspaceUUID})
	diags := dataSourceDigitalOceanADSWorkspaceRead(context.Background(), d, meta)
	requireErrorContaining(t, diags, "Error retrieving query credentials for ADS workspace ("+testWorkspaceUUID+") in mem1")
	requireNoPasswordInDiags(t, diags)
}

func TestDataSourceADSWorkspaceRead_idNotFound(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		writeNotFound(t, w)
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceDataSourceData(t, map[string]interface{}{"region": "mem1", "id": testWorkspaceUUID})
	requireErrorContaining(t, dataSourceDigitalOceanADSWorkspaceRead(context.Background(), d, meta), "Error retrieving ADS workspace")
}

func TestDataSourceADSWorkspaceRead_byName(t *testing.T) {
	t.Parallel()

	var gets atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceListBody("other", "analytics"))
	})
	mux.HandleFunc("GET "+testWorkspacesPath+"/analytics-uuid", func(w http.ResponseWriter, r *http.Request) {
		gets.Add(1)
	})
	mux.HandleFunc("GET "+testWorkspacesPath+"/analytics-uuid/query/credentials", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, credentialsBody())
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceDataSourceData(t, map[string]interface{}{"region": "mem1", "name": "analytics"})
	requireNoErrors(t, dataSourceDigitalOceanADSWorkspaceRead(context.Background(), d, meta))

	if d.Id() != "analytics-uuid" {
		t.Errorf("id = %q, want analytics-uuid", d.Id())
	}
	if got := d.Get("name"); got != "analytics" {
		t.Errorf("name = %v, want analytics", got)
	}
	if got := d.Get("query_password"); got != testQueryPassword {
		t.Errorf("query_password not set from the matched workspace's credentials")
	}
	if gets.Load() != 0 {
		t.Errorf("expected only the list call, got %d GETs by ID", gets.Load())
	}
}

func TestDataSourceADSWorkspaceRead_nameNotFound(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceListBody("other"))
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceDataSourceData(t, map[string]interface{}{"region": "mem1", "name": "analytics"})
	requireErrorContaining(t, dataSourceDigitalOceanADSWorkspaceRead(context.Background(), d, meta), "no ADS workspace found with name analytics in mem1")

	if d.Id() != "" {
		t.Errorf("id = %q, want empty", d.Id())
	}
}

func TestDataSourceADSWorkspaceRead_listError(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusForbidden, map[string]string{"id": "forbidden", "message": "not allowed"})
	})
	meta := newTestMeta(t, mux)

	d := newWorkspaceDataSourceData(t, map[string]interface{}{"region": "mem1", "name": "analytics"})
	requireErrorContaining(t, dataSourceDigitalOceanADSWorkspaceRead(context.Background(), d, meta), "error listing ADS workspaces in mem1")
}

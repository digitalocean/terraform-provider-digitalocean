package ads

import (
	"context"
	"net/http"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestDataSourceADSWorkspaces_schemaIsValid(t *testing.T) {
	t.Parallel()

	r := DataSourceDigitalOceanADSWorkspaces()
	if err := r.InternalValidate(nil, false); err != nil {
		t.Fatalf("invalid data source schema: %s", err)
	}
	if diags := r.Validate(terraform.NewResourceConfigRaw(map[string]interface{}{})); !diags.HasError() {
		t.Error("expected a validation error without region")
	}
	record := r.Schema["workspaces"].Elem.(*schema.Resource).Schema
	for _, k := range []string{"query_user", "query_password"} {
		if _, ok := record[k]; ok {
			t.Errorf("records must not expose %s", k)
		}
	}
}

func TestGetDigitalOceanADSWorkspaces(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceListBody("analytics", "staging"))
	})
	meta := newTestMeta(t, mux)

	records, err := getDigitalOceanADSWorkspaces(meta, map[string]interface{}{"region": "mem1"})
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if len(records) != 2 {
		t.Fatalf("got %d records, want 2", len(records))
	}
	for _, rec := range records {
		if _, ok := rec.(godo.ADSWorkspace); !ok {
			t.Fatalf("record type = %T, want godo.ADSWorkspace", rec)
		}
		if _, err := flattenWorkspace(rec, nil, nil); err != nil {
			t.Errorf("flattenWorkspace rejected record: %s", err)
		}
	}
}

func TestGetDigitalOceanADSWorkspaces_empty(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"workspaces": []interface{}{}})
	})
	meta := newTestMeta(t, mux)

	records, err := getDigitalOceanADSWorkspaces(meta, map[string]interface{}{"region": "mem1"})
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if len(records) != 0 {
		t.Errorf("got %d records, want 0", len(records))
	}
}

func TestGetDigitalOceanADSWorkspaces_error(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusBadRequest, map[string]string{"id": "bad_request", "message": "region is not served"})
	})
	meta := newTestMeta(t, mux)

	if _, err := getDigitalOceanADSWorkspaces(meta, map[string]interface{}{"region": "mem1"}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestDataSourceADSWorkspacesRead(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, workspaceListBody("analytics", "staging"))
	})
	meta := newTestMeta(t, mux)

	r := DataSourceDigitalOceanADSWorkspaces()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"region": "mem1",
		"filter": []interface{}{map[string]interface{}{"key": "name", "values": []interface{}{"staging"}}},
	})
	requireNoErrors(t, r.ReadContext(context.Background(), d, meta))

	if got := d.Get("workspaces.#"); got != 1 {
		t.Fatalf("workspaces.# = %v, want 1", got)
	}
	if got := d.Get("workspaces.0.id"); got != "staging-uuid" {
		t.Errorf("workspaces.0.id = %v, want staging-uuid", got)
	}
	if got := d.Get("workspaces.0.region"); got != "mem1" {
		t.Errorf("workspaces.0.region = %v, want mem1", got)
	}
}

package ads

import (
	"context"
	"net/http"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func dataFlowNamed(name, state string) map[string]interface{} {
	body := dataFlowBody(state, 1)
	body["uuid"] = name + "-uuid"
	body["name"] = name
	return body
}

// serveDataFlowPages answers the list call with two pages chained by
// next_page_token.
func serveDataFlowPages(t *testing.T, mux *http.ServeMux) {
	mux.HandleFunc("GET "+testDataFlowsPath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page_size") == "" {
			t.Error("expected page_size on list requests")
		}
		switch r.URL.Query().Get("page_token") {
		case "":
			writeJSON(t, w, http.StatusOK, map[string]interface{}{
				"data_flows":      []interface{}{dataFlowNamed("orders", "active")},
				"next_page_token": "page-2",
			})
		case "page-2":
			writeJSON(t, w, http.StatusOK, map[string]interface{}{
				"data_flows": []interface{}{dataFlowNamed("clicks", "paused")},
			})
		default:
			t.Errorf("unexpected page_token %q", r.URL.Query().Get("page_token"))
		}
	})
}

func TestDataSourceADSDataFlows_schemaIsValid(t *testing.T) {
	t.Parallel()

	r := DataSourceDigitalOceanADSDataFlows()
	if err := r.InternalValidate(nil, false); err != nil {
		t.Fatalf("invalid data source schema: %s", err)
	}
	if diags := r.Validate(terraform.NewResourceConfigRaw(map[string]interface{}{"region": "mem1"})); !diags.HasError() {
		t.Error("expected a validation error without workspace_id")
	}
	if diags := r.Validate(terraform.NewResourceConfigRaw(map[string]interface{}{"workspace_id": testWorkspaceUUID})); !diags.HasError() {
		t.Error("expected a validation error without region")
	}
	record := r.Schema["data_flows"].Elem.(*schema.Resource).Schema
	if _, ok := record["manifest"]; ok {
		t.Error("records must not expose manifest")
	}
}

func TestGetDigitalOceanADSDataFlows_pages(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	serveDataFlowPages(t, mux)
	meta := newTestMeta(t, mux)

	records, err := getDigitalOceanADSDataFlows(meta, map[string]interface{}{"region": "mem1", "workspace_id": testWorkspaceUUID})
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if len(records) != 2 {
		t.Fatalf("got %d records, want 2 across both pages", len(records))
	}
	for _, rec := range records {
		if _, ok := rec.(godo.ADSDataFlow); !ok {
			t.Fatalf("record type = %T, want godo.ADSDataFlow", rec)
		}
	}
}

func TestGetDigitalOceanADSDataFlows_empty(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testDataFlowsPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"data_flows": []interface{}{}})
	})
	meta := newTestMeta(t, mux)

	records, err := getDigitalOceanADSDataFlows(meta, map[string]interface{}{"region": "mem1", "workspace_id": testWorkspaceUUID})
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if records == nil || len(records) != 0 {
		t.Errorf("records = %v, want an empty non-nil list", records)
	}
}

func TestGetDigitalOceanADSDataFlows_error(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testDataFlowsPath, func(w http.ResponseWriter, r *http.Request) {
		writeNotFound(t, w)
	})
	meta := newTestMeta(t, mux)

	if _, err := getDigitalOceanADSDataFlows(meta, map[string]interface{}{"region": "mem1", "workspace_id": testWorkspaceUUID}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestDataSourceADSDataFlowsRead(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	serveDataFlowPages(t, mux)
	meta := newTestMeta(t, mux)

	r := DataSourceDigitalOceanADSDataFlows()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"region":       "mem1",
		"workspace_id": testWorkspaceUUID,
		"filter":       []interface{}{map[string]interface{}{"key": "state", "values": []interface{}{"paused"}}},
	})
	requireNoErrors(t, r.ReadContext(context.Background(), d, meta))

	if got := d.Get("data_flows.#"); got != 1 {
		t.Fatalf("data_flows.# = %v, want 1", got)
	}
	if got := d.Get("data_flows.0.name"); got != "clicks" {
		t.Errorf("data_flows.0.name = %v, want clicks", got)
	}
	if got := d.Get("data_flows.0.desired_replicas"); got != 0 {
		t.Errorf("data_flows.0.desired_replicas = %v, want 0 while paused", got)
	}
}

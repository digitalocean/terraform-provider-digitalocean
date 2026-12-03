package ads

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const testPlansPath = "/v2/data-cloud-platform/plans"

func TestFlattenPlans(t *testing.T) {
	t.Parallel()

	got := flattenPlans([]godo.ADSPlan{{
		RegionSlug:         "mem1",
		AvailableForCreate: true,
		QueryEngineSizes: []godo.ADSQueryEngineSize{
			{Size: "small", DropletSlug: "s-2vcpu-4gb", CPU: 2, MemoryGi: 4},
		},
	}})
	want := []map[string]interface{}{{
		"region_slug":          "mem1",
		"available_for_create": true,
		"query_engine_sizes": []map[string]interface{}{
			{"size": "small", "droplet_slug": "s-2vcpu-4gb", "cpu": 2, "memory_gi": 4},
		},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestFlattenPlans_empty(t *testing.T) {
	t.Parallel()

	if got := flattenPlans(nil); len(got) != 0 {
		t.Errorf("got %+v, want empty", got)
	}
}

func TestDataSourceADSPlans_schemaIsValid(t *testing.T) {
	t.Parallel()

	if err := DataSourceDigitalOceanADSPlans().InternalValidate(nil, false); err != nil {
		t.Fatalf("invalid data source schema: %s", err)
	}
}

func TestDataSourceADSPlansRead(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testPlansPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"plans": []interface{}{
			map[string]interface{}{
				"region_slug":          "mem1",
				"available_for_create": true,
				"query_engine_sizes": []interface{}{
					map[string]interface{}{"size": "small", "droplet_slug": "s-2vcpu-4gb", "cpu": 2, "memory_gi": 4},
					map[string]interface{}{"size": "medium", "droplet_slug": "s-4vcpu-8gb", "cpu": 4, "memory_gi": 8},
				},
			},
		}})
	})
	meta := newTestMeta(t, mux)

	r := DataSourceDigitalOceanADSPlans()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{})
	requireNoErrors(t, r.ReadContext(context.Background(), d, meta))

	if d.Id() != "ads-plans" {
		t.Errorf("id = %q, want ads-plans", d.Id())
	}
	checks := map[string]interface{}{
		"plans.#":                                1,
		"plans.0.region_slug":                    "mem1",
		"plans.0.available_for_create":           true,
		"plans.0.query_engine_sizes.#":           2,
		"plans.0.query_engine_sizes.1.size":      "medium",
		"plans.0.query_engine_sizes.1.cpu":       4,
		"plans.0.query_engine_sizes.1.memory_gi": 8,
	}
	for k, want := range checks {
		if got := d.Get(k); got != want {
			t.Errorf("%s = %v, want %v", k, got, want)
		}
	}
}

func TestDataSourceADSPlansRead_error(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testPlansPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusInternalServerError, map[string]string{"id": "server_error", "message": "boom"})
	})
	meta := newTestMeta(t, mux)

	r := DataSourceDigitalOceanADSPlans()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{})
	requireErrorContaining(t, r.ReadContext(context.Background(), d, meta), "Error retrieving ADS plans")
}

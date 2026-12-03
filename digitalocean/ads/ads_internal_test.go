package ads

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const testWorkspaceUUID = "6a8f3c2e-1b4d-4e7a-9c5f-2d8e1a3b7c90"

func testWorkspace() *godo.ADSWorkspace {
	return &godo.ADSWorkspace{
		UUID:              testWorkspaceUUID,
		OwnerUUID:         "owner-uuid",
		Name:              "analytics",
		Region:            "mem1",
		Status:            "active",
		QueryEndpoint:     "query.example.com",
		QueryInstanceSize: "medium",
	}
}

func TestExpandWorkspaceCreateRequest(t *testing.T) {
	tests := []struct {
		name     string
		raw      map[string]interface{}
		want     *godo.ADSWorkspaceCreateRequest
		wantJSON string
	}{
		{
			name: "all optional fields set",
			raw: map[string]interface{}{
				"region":              "mem1",
				"name":                "analytics",
				"query_instance_size": "medium",
			},
			want:     &godo.ADSWorkspaceCreateRequest{Name: "analytics", QueryInstanceSize: "medium"},
			wantJSON: `{"name":"analytics","query_instance_size":"medium"}`,
		},
		{
			name:     "optional fields unset leave server defaults",
			raw:      map[string]interface{}{"region": "mem1"},
			want:     &godo.ADSWorkspaceCreateRequest{},
			wantJSON: `{}`,
		},
		{
			name:     "only name set",
			raw:      map[string]interface{}{"region": "mem1", "name": "analytics"},
			want:     &godo.ADSWorkspaceCreateRequest{Name: "analytics"},
			wantJSON: `{"name":"analytics"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, workspaceResourceSchema(), tt.raw)

			got := expandWorkspaceCreateRequest(d)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}

			body, err := json.Marshal(got)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(body) != tt.wantJSON {
				t.Errorf("request body: got %s, want %s", body, tt.wantJSON)
			}
		})
	}
}

func TestSetWorkspaceAttributes(t *testing.T) {
	d := schema.TestResourceDataRaw(t, workspaceResourceSchema(), map[string]interface{}{"region": "mem1"})

	if err := setWorkspaceAttributes(d, testWorkspace()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if d.Id() != testWorkspaceUUID {
		t.Errorf("id: got %q, want %q", d.Id(), testWorkspaceUUID)
	}
	want := map[string]string{
		"region":              "mem1",
		"name":                "analytics",
		"query_instance_size": "medium",
		"status":              "active",
		"query_endpoint":      "query.example.com",
		"owner_uuid":          "owner-uuid",
	}
	for k, v := range want {
		if got := d.Get(k).(string); got != v {
			t.Errorf("%s: got %q, want %q", k, got, v)
		}
	}
}

func TestSetWorkspaceAttributes_emptyRegionKeepsConfig(t *testing.T) {
	d := schema.TestResourceDataRaw(t, workspaceResourceSchema(), map[string]interface{}{"region": "mem1"})

	ws := testWorkspace()
	ws.Region = ""
	if err := setWorkspaceAttributes(d, ws); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := d.Get("region").(string); got != "mem1" {
		t.Errorf("region: got %q, want %q", got, "mem1")
	}
}

func TestSetWorkspaceAttributes_nil(t *testing.T) {
	d := schema.TestResourceDataRaw(t, workspaceResourceSchema(), map[string]interface{}{"region": "mem1"})

	if err := setWorkspaceAttributes(d, nil); err == nil {
		t.Fatal("expected an error for a nil workspace")
	}
}

func TestFlattenWorkspace(t *testing.T) {
	got, err := flattenWorkspace(*testWorkspace(), nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := map[string]interface{}{
		"id":                  testWorkspaceUUID,
		"region":              "mem1",
		"name":                "analytics",
		"query_instance_size": "medium",
		"status":              "active",
		"query_endpoint":      "query.example.com",
		"owner_uuid":          "owner-uuid",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestFlattenWorkspace_wrongType(t *testing.T) {
	if _, err := flattenWorkspace(testWorkspace(), nil, nil); err == nil {
		t.Fatal("expected an error for a *godo.ADSWorkspace record")
	}
}

func TestWorkspace_roundTrip(t *testing.T) {
	d := schema.TestResourceDataRaw(t, workspaceResourceSchema(), map[string]interface{}{"region": "mem1"})

	ws := testWorkspace()
	if err := setWorkspaceAttributes(d, ws); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := expandWorkspaceCreateRequest(d)
	want := &godo.ADSWorkspaceCreateRequest{Name: ws.Name, QueryInstanceSize: ws.QueryInstanceSize}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip: got %+v, want %+v", got, want)
	}
}

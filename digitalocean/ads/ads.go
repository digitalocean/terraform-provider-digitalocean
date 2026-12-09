package ads

import (
	"fmt"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// queryInstanceSizeValues enumerates the query engine sizes the API accepts.
// xl, 2xl and max are request-only; the API enforces account access.
var queryInstanceSizeValues = []string{"small", "medium", "large", "xl", "2xl", "max"}

// Workspace statuses visible through the public API. A deleted workspace
// returns 404 rather than a status.
const (
	workspaceStatusPending      = "pending"
	workspaceStatusProvisioning = "provisioning"
	workspaceStatusActive       = "active"
	workspaceStatusErrored      = "errored"
)

// workspaceResourceSchema returns the resource-side schema used by
// digitalocean_ads_workspace. The API has no update endpoint for
// workspaces, so every user-settable attribute is ForceNew.
func workspaceResourceSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"region": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			Description:  "DigitalOcean region slug for the workspace",
			ValidateFunc: validation.NoZeroValues,
		},
		"name": {
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ForceNew:     true,
			Description:  "Name of the workspace. The server picks a name when omitted.",
			ValidateFunc: validation.NoZeroValues,
		},
		"query_instance_size": {
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ForceNew:     true,
			Description:  "Query engine size: 'small', 'medium', 'large', 'xl', '2xl' or 'max'. Defaults to 'small'. 'xl', '2xl' and 'max' are available only to accounts they are enabled for.",
			ValidateFunc: validation.StringInSlice(queryInstanceSizeValues, false),
		},
		"status": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Lifecycle status of the workspace, for example pending, provisioning, active or errored",
		},
		"query_endpoint": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Endpoint for querying the workspace",
		},
		"owner_uuid": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "UUID of the team that owns the workspace",
		},
	}
}

// workspaceDataSourceSchema returns the resource schema recast so every
// attribute is Computed. Lookup attributes (region, id, name) are re-set
// by the caller.
func workspaceDataSourceSchema() map[string]*schema.Schema {
	base := workspaceResourceSchema()
	for k, v := range base {
		clone := *v
		clone.Required = false
		clone.Optional = false
		clone.ForceNew = false
		clone.ValidateFunc = nil
		clone.Computed = true
		base[k] = &clone
	}
	base["id"] = &schema.Schema{
		Type:        schema.TypeString,
		Computed:    true,
		Description: "UUID of the workspace",
	}
	return base
}

// planSchema returns the schema of one entry in digitalocean_ads_plans.
func planSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"region_slug": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Region slug the plan applies to",
		},
		"available_for_create": {
			Type:        schema.TypeBool,
			Computed:    true,
			Description: "Whether the team can create workspaces in this region",
		},
		"query_engine_sizes": {
			Type:        schema.TypeList,
			Computed:    true,
			Description: "Query engine sizes the team can choose in this region",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"size": {
						Type:        schema.TypeString,
						Computed:    true,
						Description: "Value to pass as query_instance_size",
					},
					"droplet_slug": {
						Type:        schema.TypeString,
						Computed:    true,
						Description: "Droplet size slug backing the query engine",
					},
					"cpu": {
						Type:        schema.TypeInt,
						Computed:    true,
						Description: "Number of vCPUs",
					},
					"memory_gi": {
						Type:        schema.TypeInt,
						Computed:    true,
						Description: "Memory in GiB",
					},
				},
			},
		},
	}
}

func flattenPlans(plans []godo.ADSPlan) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(plans))
	for _, p := range plans {
		sizes := make([]map[string]interface{}, 0, len(p.QueryEngineSizes))
		for _, s := range p.QueryEngineSizes {
			sizes = append(sizes, map[string]interface{}{
				"size":         s.Size,
				"droplet_slug": s.DropletSlug,
				"cpu":          int(s.CPU),
				"memory_gi":    int(s.MemoryGi),
			})
		}
		out = append(out, map[string]interface{}{
			"region_slug":          p.RegionSlug,
			"available_for_create": p.AvailableForCreate,
			"query_engine_sizes":   sizes,
		})
	}
	return out
}

// expandWorkspaceCreateRequest builds the CreateWorkspace body. Region is
// not part of the body; callers pass it to CreateWorkspace separately.
// Unset optional fields stay empty so the server applies its defaults.
func expandWorkspaceCreateRequest(d *schema.ResourceData) *godo.ADSWorkspaceCreateRequest {
	req := &godo.ADSWorkspaceCreateRequest{}
	if v, ok := d.GetOk("name"); ok {
		req.Name = v.(string)
	}
	if v, ok := d.GetOk("query_instance_size"); ok {
		req.QueryInstanceSize = v.(string)
	}
	return req
}

// setWorkspaceAttributes writes the state observed on a godo.ADSWorkspace
// into the ResourceData. Region is only overwritten when the API returns
// it, because Read and Delete need it to address the workspace.
func setWorkspaceAttributes(d *schema.ResourceData, ws *godo.ADSWorkspace) error {
	if ws == nil {
		return fmt.Errorf("cannot set attributes from nil workspace")
	}
	d.SetId(ws.UUID)
	values := map[string]interface{}{
		"name":                ws.Name,
		"query_instance_size": ws.QueryInstanceSize,
		"status":              ws.Status,
		"query_endpoint":      ws.QueryEndpoint,
		"owner_uuid":          ws.OwnerUUID,
	}
	if ws.Region != "" {
		values["region"] = ws.Region
	}
	for k, v := range values {
		if err := d.Set(k, v); err != nil {
			return fmt.Errorf("error setting %s: %w", k, err)
		}
	}
	return nil
}

// flattenWorkspace flattens a godo.ADSWorkspace into the map shape the
// datalist datasource expects.
func flattenWorkspace(rawRecord, _ interface{}, _ map[string]interface{}) (map[string]interface{}, error) {
	ws, ok := rawRecord.(godo.ADSWorkspace)
	if !ok {
		return nil, fmt.Errorf("unexpected record type %T", rawRecord)
	}
	return map[string]interface{}{
		"id":                  ws.UUID,
		"region":              ws.Region,
		"name":                ws.Name,
		"query_instance_size": ws.QueryInstanceSize,
		"status":              ws.Status,
		"query_endpoint":      ws.QueryEndpoint,
		"owner_uuid":          ws.OwnerUUID,
	}, nil
}

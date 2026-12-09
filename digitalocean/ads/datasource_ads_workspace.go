package ads

import (
	"context"
	"fmt"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// DataSourceDigitalOceanADSWorkspace returns a data source that looks up an
// ADS workspace in a region by `id` or by `name`.
func DataSourceDigitalOceanADSWorkspace() *schema.Resource {
	recordSchema := workspaceDataSourceSchema()
	recordSchema["region"] = &schema.Schema{
		Type:         schema.TypeString,
		Required:     true,
		Description:  "DigitalOcean region slug for the workspace",
		ValidateFunc: validation.NoZeroValues,
	}
	recordSchema["id"] = &schema.Schema{
		Type:         schema.TypeString,
		Optional:     true,
		Computed:     true,
		Description:  "UUID of the workspace",
		ValidateFunc: validation.NoZeroValues,
		ExactlyOneOf: []string{"id", "name"},
	}
	recordSchema["name"] = &schema.Schema{
		Type:         schema.TypeString,
		Optional:     true,
		Computed:     true,
		Description:  "Name of the workspace",
		ValidateFunc: validation.NoZeroValues,
		ExactlyOneOf: []string{"id", "name"},
	}
	recordSchema["query_user"] = &schema.Schema{
		Type:        schema.TypeString,
		Computed:    true,
		Description: "User name for connecting to the query endpoint",
	}
	recordSchema["query_password"] = &schema.Schema{
		Type:        schema.TypeString,
		Computed:    true,
		Sensitive:   true,
		Description: "Password for connecting to the query endpoint",
	}

	return &schema.Resource{
		ReadContext: dataSourceDigitalOceanADSWorkspaceRead,
		Schema:      recordSchema,
	}
}

func dataSourceDigitalOceanADSWorkspaceRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()
	region := d.Get("region").(string)

	var found *godo.ADSWorkspace
	if id, ok := d.GetOk("id"); ok {
		ws, _, err := client.ADS.GetWorkspace(ctx, region, id.(string))
		if err != nil {
			return diag.Errorf("Error retrieving ADS workspace (%s) in %s: %s", id.(string), region, err)
		}
		found = ws
	} else if name, ok := d.GetOk("name"); ok {
		ws, err := findWorkspaceByName(ctx, client, region, name.(string))
		if err != nil {
			return diag.FromErr(err)
		}
		found = ws
	}

	if err := setWorkspaceAttributes(d, found); err != nil {
		return diag.FromErr(err)
	}

	// The server refuses credentials until query infrastructure is ready,
	// which the public status reports as active.
	user, password := "", ""
	if found.Status == workspaceStatusActive {
		creds, _, err := client.ADS.GetWorkspaceQueryCredentials(ctx, region, found.UUID)
		if err != nil {
			return diag.Errorf("Error retrieving query credentials for ADS workspace (%s) in %s: %s", found.UUID, region, err)
		}
		user, password = creds.User, creds.Password
	}
	if err := d.Set("query_user", user); err != nil {
		return diag.Errorf("error setting query_user: %s", err)
	}
	if err := d.Set("query_password", password); err != nil {
		return diag.Errorf("error setting query_password: %s", err)
	}
	return nil
}

// findWorkspaceByName lists the workspaces in region and returns the one
// named name. Names are unique per owner among live workspaces, so the
// first match is the only one.
func findWorkspaceByName(ctx context.Context, client *godo.Client, region, name string) (*godo.ADSWorkspace, error) {
	list, _, err := client.ADS.ListWorkspaces(ctx, region)
	if err != nil {
		return nil, fmt.Errorf("error listing ADS workspaces in %s: %s", region, err)
	}
	for i := range list.Workspaces {
		if list.Workspaces[i].Name == name {
			return &list.Workspaces[i], nil
		}
	}
	return nil, fmt.Errorf("no ADS workspace found with name %s in %s", name, region)
}

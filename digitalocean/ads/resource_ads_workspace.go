package ads

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ResourceDigitalOceanADSWorkspace returns the digitalocean_ads_workspace
// resource schema. The API has no update endpoint, so there is no
// UpdateContext and every user-settable attribute is ForceNew.
func ResourceDigitalOceanADSWorkspace() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceDigitalOceanADSWorkspaceCreate,
		ReadContext:   resourceDigitalOceanADSWorkspaceRead,
		DeleteContext: resourceDigitalOceanADSWorkspaceDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceDigitalOceanADSWorkspaceImport,
		},
		// Matches the server's provisioning workflow limit. Delete returns
		// once the API accepts it, so it has no timeout.
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(45 * time.Minute),
		},
		Schema: workspaceResourceSchema(),
	}
}

func resourceDigitalOceanADSWorkspaceCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	region := d.Get("region").(string)
	req := expandWorkspaceCreateRequest(d)

	log.Printf("[DEBUG] ADS workspace create request: name=%q region=%q query_instance_size=%q", req.Name, region, req.QueryInstanceSize)

	ws, _, err := client.ADS.CreateWorkspace(ctx, region, req)
	if err != nil {
		return diag.Errorf("Error creating ADS workspace in %s: %s", region, err)
	}

	d.SetId(ws.UUID)
	log.Printf("[INFO] ADS workspace created, ID: %s, region: %s", d.Id(), region)

	stateConf := &retry.StateChangeConf{
		Pending:    []string{workspaceStatusPending, workspaceStatusProvisioning},
		Target:     []string{workspaceStatusActive},
		Refresh:    workspaceStatusRefreshFunc(ctx, client, region, d.Id()),
		Timeout:    d.Timeout(schema.TimeoutCreate),
		Delay:      5 * time.Second,
		MinTimeout: 3 * time.Second,
	}
	if _, err := stateConf.WaitForStateContext(ctx); err != nil {
		return diag.Errorf("Error waiting for ADS workspace (%s) in %s to become active: %s", d.Id(), region, err)
	}

	return resourceDigitalOceanADSWorkspaceRead(ctx, d, meta)
}

func resourceDigitalOceanADSWorkspaceRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	region := d.Get("region").(string)
	ws, resp, err := client.ADS.GetWorkspace(ctx, region, d.Id())
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			log.Printf("[WARN] ADS workspace (%s) in %s not found - removing from state", d.Id(), region)
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error retrieving ADS workspace (%s) in %s: %s", d.Id(), region, err)
	}

	if err := setWorkspaceAttributes(d, ws); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func resourceDigitalOceanADSWorkspaceDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	region := d.Get("region").(string)
	resp, err := client.ADS.DeleteWorkspace(ctx, region, d.Id())
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			return nil
		}
		return diag.Errorf("Error deleting ADS workspace (%s) in %s: %s", d.Id(), region, err)
	}

	log.Printf("[INFO] ADS workspace deleted, ID: %s, region: %s", d.Id(), region)
	return nil
}

// resourceDigitalOceanADSWorkspaceImport accepts a "region,uuid" import ID
// because every workspace API call is addressed by region.
func resourceDigitalOceanADSWorkspaceImport(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	parts := strings.Split(d.Id(), ",")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("import ID must be in the form 'region,uuid', got %q", d.Id())
	}
	if err := d.Set("region", parts[0]); err != nil {
		return nil, err
	}
	d.SetId(parts[1])
	return []*schema.ResourceData{d}, nil
}

// workspaceStatusRefreshFunc reports the workspace status for the create
// waiter. `errored` fails the wait immediately, even though the server may
// still retry provisioning.
func workspaceStatusRefreshFunc(ctx context.Context, client *godo.Client, region, id string) retry.StateRefreshFunc {
	return func() (interface{}, string, error) {
		ws, _, err := client.ADS.GetWorkspace(ctx, region, id)
		if err != nil {
			return nil, "", err
		}
		if ws.Status == workspaceStatusErrored {
			return ws, ws.Status, fmt.Errorf("ADS workspace %s in %s entered errored state", id, region)
		}
		return ws, ws.Status, nil
	}
}

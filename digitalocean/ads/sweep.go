package ads

import (
	"context"
	"log"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/sweep"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func init() {
	resource.AddTestSweepers("digitalocean_ads_data_flow", &resource.Sweeper{
		Name: "digitalocean_ads_data_flow",
		F:    sweepADSDataFlows,
	})

	resource.AddTestSweepers("digitalocean_ads_workspace", &resource.Sweeper{
		Name:         "digitalocean_ads_workspace",
		F:            sweepADSWorkspaces,
		Dependencies: []string{"digitalocean_ads_data_flow"},
	})
}

// testWorkspaces lists the test workspaces in region. Regions ADS does not
// serve return an error from the list call and yield no workspaces.
func testWorkspaces(client *godo.Client, region string) []godo.ADSWorkspace {
	list, _, err := client.ADS.ListWorkspaces(context.Background(), region)
	if err != nil {
		log.Printf("[WARN] Skipping ADS sweep in %s: %s", region, err)
		return nil
	}
	var out []godo.ADSWorkspace
	for _, ws := range list.Workspaces {
		if strings.HasPrefix(ws.Name, sweep.TestNamePrefix) {
			out = append(out, ws)
		}
	}
	return out
}

// sweepADSDataFlows deletes every data flow in test workspaces. Data flow
// names come from manifests, so the workspace name marks them as test-owned.
func sweepADSDataFlows(region string) error {
	meta, err := sweep.SharedConfigForRegion(region)
	if err != nil {
		return err
	}
	client := meta.(*config.CombinedConfig).GodoClient()

	for _, ws := range testWorkspaces(client, region) {
		records, err := getDigitalOceanADSDataFlows(meta, map[string]interface{}{"region": region, "workspace_id": ws.UUID})
		if err != nil {
			return err
		}
		for _, rec := range records {
			df := rec.(godo.ADSDataFlow)
			log.Printf("[DEBUG] Destroying ADS data flow %s (%s) in workspace %s", df.Name, df.UUID, ws.Name)
			resp, err := client.ADS.DeleteDataFlow(context.Background(), region, ws.UUID, df.UUID)
			if err != nil && !isNotFound(resp) {
				return err
			}
		}
	}
	return nil
}

// sweepADSWorkspaces deletes test workspaces in region.
func sweepADSWorkspaces(region string) error {
	meta, err := sweep.SharedConfigForRegion(region)
	if err != nil {
		return err
	}
	client := meta.(*config.CombinedConfig).GodoClient()

	for _, ws := range testWorkspaces(client, region) {
		log.Printf("[DEBUG] Destroying ADS workspace %s (%s)", ws.Name, ws.UUID)
		resp, err := client.ADS.DeleteWorkspace(context.Background(), region, ws.UUID)
		if err != nil && !isNotFound(resp) {
			return err
		}
	}
	return nil
}

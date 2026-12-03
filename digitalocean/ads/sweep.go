package ads

import (
	"context"
	"log"
	"strings"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/sweep"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func init() {
	resource.AddTestSweepers("digitalocean_ads_workspace", &resource.Sweeper{
		Name: "digitalocean_ads_workspace",
		F:    sweepADSWorkspaces,
	})
}

// sweepADSWorkspaces deletes test workspaces in region. Regions ADS does not
// serve return an error from the list call and are skipped.
func sweepADSWorkspaces(region string) error {
	meta, err := sweep.SharedConfigForRegion(region)
	if err != nil {
		return err
	}
	client := meta.(*config.CombinedConfig).GodoClient()

	list, _, err := client.ADS.ListWorkspaces(context.Background(), region)
	if err != nil {
		log.Printf("[WARN] Skipping ADS workspace sweep in %s: %s", region, err)
		return nil
	}
	for _, ws := range list.Workspaces {
		if !strings.HasPrefix(ws.Name, sweep.TestNamePrefix) {
			continue
		}
		log.Printf("[DEBUG] Destroying ADS workspace %s (%s)", ws.Name, ws.UUID)
		if _, err := client.ADS.DeleteWorkspace(context.Background(), region, ws.UUID); err != nil {
			return err
		}
	}
	return nil
}

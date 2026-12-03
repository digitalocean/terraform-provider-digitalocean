package ads

import (
	"context"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// DataSourceDigitalOceanADSPlans returns a data source listing the regions
// and query engine sizes the team can use when creating a workspace.
func DataSourceDigitalOceanADSPlans() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceDigitalOceanADSPlansRead,
		Schema: map[string]*schema.Schema{
			"plans": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "Regions and query engine sizes available to the team",
				Elem:        &schema.Resource{Schema: planSchema()},
			},
		},
	}
}

func dataSourceDigitalOceanADSPlansRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	resp, _, err := client.ADS.ListPlans(ctx)
	if err != nil {
		return diag.Errorf("Error retrieving ADS plans: %s", err)
	}

	d.SetId("ads-plans")
	if err := d.Set("plans", flattenPlans(resp.Plans)); err != nil {
		return diag.Errorf("Error setting plans: %s", err)
	}
	return nil
}

package ads

import (
	"context"
	"fmt"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/internal/datalist"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// DataSourceDigitalOceanADSWorkspaces returns a plural data source over the
// workspaces in one region. `filter` and `sort` come from the datalist
// framework. Query credentials are only exposed by the singular data source.
func DataSourceDigitalOceanADSWorkspaces() *schema.Resource {
	dataListConfig := &datalist.ResourceConfig{
		RecordSchema:        workspaceDataSourceSchema(),
		ResultAttributeName: "workspaces",
		GetRecords:          getDigitalOceanADSWorkspaces,
		FlattenRecord:       flattenWorkspace,
		ExtraQuerySchema: map[string]*schema.Schema{
			"region": {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "DigitalOcean region slug to list workspaces in",
				ValidateFunc: validation.NoZeroValues,
			},
		},
	}
	return datalist.NewResource(dataListConfig)
}

func getDigitalOceanADSWorkspaces(meta interface{}, extra map[string]interface{}) ([]interface{}, error) {
	client := meta.(*config.CombinedConfig).GodoClient()
	region, _ := extra["region"].(string)

	list, _, err := client.ADS.ListWorkspaces(context.Background(), region)
	if err != nil {
		return nil, fmt.Errorf("error listing ADS workspaces in %s: %w", region, err)
	}

	records := make([]interface{}, 0, len(list.Workspaces))
	for _, ws := range list.Workspaces {
		records = append(records, ws)
	}
	return records, nil
}

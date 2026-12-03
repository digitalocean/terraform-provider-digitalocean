package ads

import (
	"context"
	"fmt"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/internal/datalist"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const dataFlowListPageSize = 100

// DataSourceDigitalOceanADSDataFlows returns a plural data source over the
// data flows in one workspace. `filter` and `sort` come from the datalist
// framework.
func DataSourceDigitalOceanADSDataFlows() *schema.Resource {
	dataListConfig := &datalist.ResourceConfig{
		RecordSchema:        dataFlowComputedSchema(),
		ResultAttributeName: "data_flows",
		GetRecords:          getDigitalOceanADSDataFlows,
		FlattenRecord:       flattenDataFlow,
		ExtraQuerySchema: map[string]*schema.Schema{
			"region": {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "DigitalOcean region slug of the workspace",
				ValidateFunc: validation.NoZeroValues,
			},
			"workspace_id": {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "UUID of the workspace to list data flows in",
				ValidateFunc: validation.NoZeroValues,
			},
		},
	}
	return datalist.NewResource(dataListConfig)
}

func getDigitalOceanADSDataFlows(meta interface{}, extra map[string]interface{}) ([]interface{}, error) {
	client := meta.(*config.CombinedConfig).GodoClient()
	region, _ := extra["region"].(string)
	workspace, _ := extra["workspace_id"].(string)

	req := &godo.ADSDataFlowListRequest{
		Region:    region,
		Workspace: workspace,
		PageSize:  dataFlowListPageSize,
	}
	var records []interface{}
	for {
		page, _, err := client.ADS.ListDataFlows(context.Background(), req)
		if err != nil {
			return nil, fmt.Errorf("error listing ADS data flows in workspace %s (%s): %w", workspace, region, err)
		}
		for _, df := range page.DataFlows {
			records = append(records, df)
		}
		if page.NextPageToken == "" {
			break
		}
		req.PageToken = page.NextPageToken
	}
	if records == nil {
		records = []interface{}{}
	}
	return records, nil
}

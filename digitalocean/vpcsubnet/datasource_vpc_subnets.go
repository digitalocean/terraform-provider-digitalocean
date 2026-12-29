package vpcsubnet

import (
	"fmt"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/internal/datalist"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func DataSourceDigitalOceanVPCSubnets() *schema.Resource {
	dataListConfig := &datalist.ResourceConfig{
		RecordSchema:        vpcSubnetRecordSchema(),
		ResultAttributeName: "subnets",
		ExtraQuerySchema: map[string]*schema.Schema{
			"vpc_uuid": {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "The ID of the VPC whose subnets will be listed",
				ValidateFunc: validation.NoZeroValues,
			},
		},
		GetRecords:    getDigitalOceanVPCSubnets,
		FlattenRecord: flattenDigitalOceanVPCSubnet,
	}

	return datalist.NewResource(dataListConfig)
}

func vpcSubnetRecordSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"id": {
			Type:        schema.TypeString,
			Description: "The ID of the VPC subnet",
		},
		"vpc_uuid": {
			Type:        schema.TypeString,
			Description: "The ID of the VPC to which the subnet belongs",
		},
		"name": {
			Type:        schema.TypeString,
			Description: "The name of the VPC subnet",
		},
		"ip_range": {
			Type:        schema.TypeString,
			Description: "The range of IP addresses for the VPC subnet in CIDR notation",
		},
		"urn": {
			Type:        schema.TypeString,
			Description: "The uniform resource name (URN) for the VPC subnet",
		},
		"region": {
			Type:        schema.TypeString,
			Description: "The DigitalOcean region slug for the VPC subnet's location",
		},
		"default": {
			Type:        schema.TypeBool,
			Description: "Whether or not the VPC subnet is the default subnet for the VPC",
		},
		"type": {
			Type:        schema.TypeString,
			Description: "The type of the VPC subnet. One of REGULAR, MANAGED, or OVERLAY.",
		},
		"created_at": {
			Type:        schema.TypeString,
			Description: "The date and time of when the VPC subnet was created",
		},
	}
}

func getDigitalOceanVPCSubnets(meta interface{}, extra map[string]interface{}) ([]interface{}, error) {
	client := meta.(*config.CombinedConfig).GodoClient()

	vpcID, ok := extra["vpc_uuid"].(string)
	if !ok || vpcID == "" {
		return nil, fmt.Errorf("unable to find `vpc_uuid` key from query data")
	}

	subnets, err := listVPCSubnets(client, vpcID)
	if err != nil {
		return nil, err
	}

	records := make([]interface{}, len(subnets))
	for i, subnet := range subnets {
		records[i] = subnet
	}

	return records, nil
}

func flattenDigitalOceanVPCSubnet(record, _ interface{}, extra map[string]interface{}) (map[string]interface{}, error) {
	subnet, ok := record.(*godo.VPCSubnet)
	if !ok {
		return nil, fmt.Errorf("unexpected record type %T", record)
	}

	vpcID, _ := extra["vpc_uuid"].(string)

	return map[string]interface{}{
		"id":         subnet.ID,
		"vpc_uuid":   vpcID,
		"name":       subnet.Name,
		"ip_range":   subnet.IPRange,
		"urn":        subnet.URN,
		"region":     subnet.Region,
		"default":    subnet.Default,
		"type":       subnet.Type,
		"created_at": subnet.CreatedAt.UTC().String(),
	}, nil
}

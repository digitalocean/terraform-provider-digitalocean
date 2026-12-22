package vpcsubnet

import (
	"context"
	"fmt"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func DataSourceDigitalOceanVPCSubnet() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceDigitalOceanVPCSubnetRead,
		Schema: map[string]*schema.Schema{
			"vpc_uuid": {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "The ID of the VPC to which the subnet belongs",
				ValidateFunc: validation.NoZeroValues,
			},
			"id": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				Description:  "The ID of the VPC subnet",
				ValidateFunc: validation.NoZeroValues,
				ExactlyOneOf: []string{"id", "name"},
			},
			"name": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				Description:  "The name of the VPC subnet",
				ValidateFunc: validation.NoZeroValues,
				ExactlyOneOf: []string{"id", "name"},
			},
			"ip_range": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The range of IP addresses for the VPC subnet in CIDR notation",
			},
			"urn": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The uniform resource name (URN) for the VPC subnet",
			},
			"region": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The DigitalOcean region slug for the VPC subnet's location",
			},
			"default": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether or not the VPC subnet is the default subnet for the VPC",
			},
			"type": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The type of the VPC subnet. One of REGULAR, MANAGED, or OVERLAY.",
			},
			"created_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The date and time of when the VPC subnet was created",
			},
		},
	}
}

func dataSourceDigitalOceanVPCSubnetRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()
	vpcID := d.Get("vpc_uuid").(string)

	var found *godo.VPCSubnet
	if id, ok := d.GetOk("id"); ok {
		subnet, _, err := client.VPCs.GetSubnet(context.Background(), vpcID, id.(string))
		if err != nil {
			return diag.Errorf("Error retrieving VPC subnet: %s", err)
		}
		found = subnet
	} else if name, ok := d.GetOk("name"); ok {
		subnets, err := listVPCSubnets(client, vpcID)
		if err != nil {
			return diag.Errorf("Error retrieving VPC subnet: %s", err)
		}

		subnet, err := findVPCSubnetByName(subnets, name.(string))
		if err != nil {
			return diag.Errorf("Error retrieving VPC subnet: %s", err)
		}
		found = subnet
	}

	if found == nil {
		return diag.Errorf("Bad Request: %s", fmt.Errorf("'name' or 'id' must be provided"))
	}

	setVPCSubnetAttributes(d, found)

	return nil
}

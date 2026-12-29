package vpcsubnet

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/internal/mutexkv"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var mutexKV = mutexkv.NewMutexKV()

func ResourceDigitalOceanVPCSubnet() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceDigitalOceanVPCSubnetCreate,
		ReadContext:   resourceDigitalOceanVPCSubnetRead,
		UpdateContext: resourceDigitalOceanVPCSubnetUpdate,
		DeleteContext: resourceDigitalOceanVPCSubnetDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceDigitalOceanVPCSubnetImport,
		},

		Schema: map[string]*schema.Schema{
			"vpc_uuid": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "The ID of the VPC to which the subnet belongs",
				ValidateFunc: validation.NoZeroValues,
			},
			"name": {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "The name of the VPC subnet",
				ValidateFunc: validateSubnetName,
			},
			"ip_range": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				Description:  "The range of IP addresses for the VPC subnet in CIDR notation. When omitted, DigitalOcean assigns a range.",
				ValidateFunc: validateSubnetIPRange,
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

		Timeouts: &schema.ResourceTimeout{
			Delete: schema.DefaultTimeout(2 * time.Minute),
		},
	}
}

func resourceDigitalOceanVPCSubnetCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	vpcID := d.Get("vpc_uuid").(string)
	createRequest := &godo.VPCSubnetCreateRequest{
		Name: d.Get("name").(string),
	}
	if v, ok := d.GetOk("ip_range"); ok {
		createRequest.IPRange = v.(string)
	}

	// Serialize subnet creates in a VPC so automatic IP range assignment
	// cannot race with another create in the same network.
	key := fmt.Sprintf("resource_digitalocean_vpc_subnet/%s", vpcID)
	mutexKV.Lock(key)
	defer mutexKV.Unlock(key)

	log.Printf("[DEBUG] VPC subnet create request: %#v", createRequest)
	subnet, _, err := client.VPCs.CreateSubnet(context.Background(), vpcID, createRequest)
	if err != nil {
		return diag.Errorf("Error creating VPC subnet: %s", err)
	}

	d.SetId(subnet.ID)
	log.Printf("[INFO] VPC subnet created, ID: %s", d.Id())

	return resourceDigitalOceanVPCSubnetRead(ctx, d, meta)
}

func resourceDigitalOceanVPCSubnetRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	vpcID := d.Get("vpc_uuid").(string)
	subnet, resp, err := client.VPCs.GetSubnet(context.Background(), vpcID, d.Id())
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			log.Printf("[DEBUG] VPC subnet (%s) was not found - removing from state", d.Id())
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error reading VPC subnet: %s", err)
	}

	setVPCSubnetAttributes(d, subnet)

	return nil
}

func resourceDigitalOceanVPCSubnetUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	if d.HasChange("name") {
		updateRequest := &godo.VPCSubnetUpdateRequest{
			Name: d.Get("name").(string),
		}
		_, _, err := client.VPCs.UpdateSubnet(context.Background(), d.Get("vpc_uuid").(string), d.Id(), updateRequest)
		if err != nil {
			return diag.Errorf("Error updating VPC subnet: %s", err)
		}
		log.Printf("[INFO] Updated VPC subnet")
	}

	return resourceDigitalOceanVPCSubnetRead(ctx, d, meta)
}

func resourceDigitalOceanVPCSubnetDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()
	vpcID := d.Get("vpc_uuid").(string)
	subnetID := d.Id()

	err := retry.RetryContext(ctx, d.Timeout(schema.TimeoutDelete), func() *retry.RetryError {
		resp, err := client.VPCs.DeleteSubnet(context.Background(), vpcID, subnetID)
		if err != nil {
			if resp != nil && resp.StatusCode == http.StatusNotFound {
				return nil
			}
			// Retry while member resources are still being removed.
			if resp != nil && (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusConflict) {
				return retry.RetryableError(err)
			}
			return retry.NonRetryableError(fmt.Errorf("Error deleting VPC subnet: %s", err))
		}

		return nil
	})
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")
	log.Printf("[INFO] VPC subnet deleted, ID: %s", subnetID)

	return nil
}

func resourceDigitalOceanVPCSubnetImport(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	vpcID, subnetID, err := parseVPCSubnetImportID(d.Id())
	if err != nil {
		return nil, err
	}

	client := meta.(*config.CombinedConfig).GodoClient()
	_, resp, err := client.VPCs.GetSubnet(ctx, vpcID, subnetID)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("VPC subnet %s not found in VPC %s. Please verify the ID is correct", subnetID, vpcID)
		}
		return nil, fmt.Errorf("error retrieving VPC subnet: %s", err)
	}

	d.SetId(subnetID)
	if err := d.Set("vpc_uuid", vpcID); err != nil {
		return nil, err
	}

	return []*schema.ResourceData{d}, nil
}

func parseVPCSubnetImportID(id string) (string, string, error) {
	parts := strings.Split(id, ",")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("VPC subnet import ID must be the VPC ID and subnet ID joined with a comma (e.g. `vpc_uuid,subnet_uuid`)")
	}

	return parts[0], parts[1], nil
}

func setVPCSubnetAttributes(d *schema.ResourceData, subnet *godo.VPCSubnet) {
	d.SetId(subnet.ID)
	d.Set("name", subnet.Name)
	d.Set("ip_range", subnet.IPRange)
	d.Set("urn", subnet.URN)
	d.Set("region", subnet.Region)
	d.Set("default", subnet.Default)
	d.Set("type", subnet.Type)
	d.Set("created_at", subnet.CreatedAt.UTC().String())
}

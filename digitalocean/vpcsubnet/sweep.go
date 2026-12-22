package vpcsubnet

import (
	"context"
	"log"
	"net/http"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/sweep"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func init() {
	resource.AddTestSweepers("digitalocean_vpc_subnet", &resource.Sweeper{
		Name: "digitalocean_vpc_subnet",
		F:    sweepVPCSubnet,
		Dependencies: []string{
			"digitalocean_droplet",
			"digitalocean_kubernetes_cluster",
			"digitalocean_loadbalancer",
		},
	})
}

func sweepVPCSubnet(region string) error {
	meta, err := sweep.SharedConfigForRegion(region)
	if err != nil {
		return err
	}

	client := meta.(*config.CombinedConfig).GodoClient()

	opt := &godo.ListOptions{Page: 1, PerPage: 200}
	for {
		vpcs, resp, err := client.VPCs.List(context.Background(), opt)
		if err != nil {
			return err
		}

		for _, vpc := range vpcs {
			if err := sweepVPCSubnets(client, vpc.ID); err != nil {
				return err
			}
		}

		if resp.Links == nil || resp.Links.IsLastPage() {
			break
		}

		page, err := resp.Links.CurrentPage()
		if err != nil {
			return err
		}
		opt.Page = page + 1
	}

	return nil
}

func sweepVPCSubnets(client *godo.Client, vpcID string) error {
	subnets, err := listVPCSubnets(client, vpcID)
	if err != nil {
		return err
	}

	for _, subnet := range subnets {
		if subnet.Default || !strings.HasPrefix(subnet.Name, sweep.TestNamePrefix) {
			continue
		}

		log.Printf("[DEBUG] Destroying VPC subnet %s", subnet.Name)
		resp, err := client.VPCs.DeleteSubnet(context.Background(), vpcID, subnet.ID)
		if err != nil {
			if resp != nil && (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusConflict) {
				log.Printf("[DEBUG] Skipping VPC subnet %s; still contains resources", subnet.Name)
				continue
			}
			return err
		}
	}

	return nil
}

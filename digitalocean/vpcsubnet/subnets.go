package vpcsubnet

import (
	"context"
	"fmt"

	"github.com/digitalocean/godo"
)

func listVPCSubnets(client *godo.Client, vpcID string) ([]*godo.VPCSubnet, error) {
	subnets := []*godo.VPCSubnet{}
	opts := &godo.ListOptions{
		Page:    1,
		PerPage: 200,
	}

	for {
		page, resp, err := client.VPCs.ListSubnets(context.Background(), vpcID, opts)
		if err != nil {
			return subnets, fmt.Errorf("error retrieving VPC subnets: %s", err)
		}

		subnets = append(subnets, page...)

		if resp.Links == nil || resp.Links.IsLastPage() {
			break
		}

		current, err := resp.Links.CurrentPage()
		if err != nil {
			return subnets, fmt.Errorf("error retrieving VPC subnets: %s", err)
		}

		opts.Page = current + 1
	}

	return subnets, nil
}

func findVPCSubnetByName(subnets []*godo.VPCSubnet, name string) (*godo.VPCSubnet, error) {
	results := make([]*godo.VPCSubnet, 0)
	for _, subnet := range subnets {
		if subnet.Name == name {
			results = append(results, subnet)
		}
	}
	if len(results) == 1 {
		return results[0], nil
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("no VPC subnet found with name %s", name)
	}

	return nil, fmt.Errorf("too many VPC subnets found with name %s (found %d, expected 1)", name, len(results))
}

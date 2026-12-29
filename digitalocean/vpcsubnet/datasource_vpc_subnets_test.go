package vpcsubnet_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAccDataSourceDigitalOceanVPCSubnets_Basic(t *testing.T) {
	vpcName := acceptance.RandomTestName()
	name := acceptance.RandomTestName()
	config := fmt.Sprintf(testAccCheckDataSourceDigitalOceanVPCSubnetsConfig_Basic, vpcName, name)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanVPCSubnetsContains("data.digitalocean_vpc_subnets.all", "digitalocean_vpc_subnet.foobar"),
					resource.TestCheckResourceAttr("data.digitalocean_vpc_subnets.filtered", "subnets.#", "1"),
					resource.TestCheckResourceAttrPair("data.digitalocean_vpc_subnets.filtered", "subnets.0.id", "digitalocean_vpc_subnet.foobar", "id"),
					resource.TestCheckResourceAttrPair("data.digitalocean_vpc_subnets.filtered", "subnets.0.name", "digitalocean_vpc_subnet.foobar", "name"),
					resource.TestCheckResourceAttrPair("data.digitalocean_vpc_subnets.filtered", "subnets.0.ip_range", "digitalocean_vpc_subnet.foobar", "ip_range"),
					resource.TestCheckResourceAttrPair("data.digitalocean_vpc_subnets.filtered", "subnets.0.urn", "digitalocean_vpc_subnet.foobar", "urn"),
					resource.TestCheckResourceAttrPair("data.digitalocean_vpc_subnets.filtered", "subnets.0.region", "digitalocean_vpc_subnet.foobar", "region"),
					resource.TestCheckResourceAttrPair("data.digitalocean_vpc_subnets.filtered", "subnets.0.type", "digitalocean_vpc_subnet.foobar", "type"),
					resource.TestCheckResourceAttrPair("data.digitalocean_vpc_subnets.filtered", "subnets.0.vpc_uuid", "digitalocean_vpc.foobar", "id"),
					resource.TestCheckResourceAttr("data.digitalocean_vpc_subnets.filtered", "subnets.0.default", "false"),
				),
			},
		},
	})
}

func testAccCheckDigitalOceanVPCSubnetsContains(dataSourceName, subnetResourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		dataSource, ok := s.RootModule().Resources[dataSourceName]
		if !ok {
			return fmt.Errorf("Not found: %s", dataSourceName)
		}
		subnet, ok := s.RootModule().Resources[subnetResourceName]
		if !ok {
			return fmt.Errorf("Not found: %s", subnetResourceName)
		}

		count, err := strconv.Atoi(dataSource.Primary.Attributes["subnets.#"])
		if err != nil {
			return fmt.Errorf("invalid subnet count in %s: %s", dataSourceName, dataSource.Primary.Attributes["subnets.#"])
		}

		for i := 0; i < count; i++ {
			if dataSource.Primary.Attributes[fmt.Sprintf("subnets.%d.id", i)] == subnet.Primary.ID {
				return nil
			}
		}

		return fmt.Errorf("subnet %s not found in %s", subnet.Primary.ID, dataSourceName)
	}
}

const testAccCheckDataSourceDigitalOceanVPCSubnetsConfig_Basic = `
resource "digitalocean_vpc" "foobar" {
  name   = "%s"
  region = "nyc3"
}

resource "digitalocean_vpc_subnet" "foobar" {
  vpc_uuid = digitalocean_vpc.foobar.id
  name     = "%s"
}

data "digitalocean_vpc_subnets" "all" {
  vpc_uuid   = digitalocean_vpc.foobar.id
  depends_on = [digitalocean_vpc_subnet.foobar]
}

data "digitalocean_vpc_subnets" "filtered" {
  vpc_uuid = digitalocean_vpc.foobar.id

  filter {
    key    = "name"
    values = [digitalocean_vpc_subnet.foobar.name]
  }
}
`

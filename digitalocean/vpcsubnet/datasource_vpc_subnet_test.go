package vpcsubnet_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccDataSourceDigitalOceanVPCSubnet_ByID(t *testing.T) {
	vpcName := acceptance.RandomTestName()
	name := acceptance.RandomTestName()
	resourceConfig := fmt.Sprintf(testAccCheckDigitalOceanVPCSubnetConfig_Basic, vpcName, name)
	dataSourceConfig := `
data "digitalocean_vpc_subnet" "foobar" {
  vpc_uuid = digitalocean_vpc.foobar.id
  id       = digitalocean_vpc_subnet.foobar.id
}
`

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: resourceConfig,
			},
			{
				Config: resourceConfig + dataSourceConfig,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanVPCSubnetExists("data.digitalocean_vpc_subnet.foobar"),
					resource.TestCheckResourceAttr("data.digitalocean_vpc_subnet.foobar", "name", name),
					resource.TestCheckResourceAttr("data.digitalocean_vpc_subnet.foobar", "default", "false"),
					resource.TestCheckResourceAttr("data.digitalocean_vpc_subnet.foobar", "type", "REGULAR"),
					resource.TestCheckResourceAttr("data.digitalocean_vpc_subnet.foobar", "region", "nyc3"),
					resource.TestCheckResourceAttrSet("data.digitalocean_vpc_subnet.foobar", "ip_range"),
					resource.TestCheckResourceAttrSet("data.digitalocean_vpc_subnet.foobar", "urn"),
					resource.TestCheckResourceAttrSet("data.digitalocean_vpc_subnet.foobar", "created_at"),
					resource.TestCheckResourceAttrPair("data.digitalocean_vpc_subnet.foobar", "id", "digitalocean_vpc_subnet.foobar", "id"),
					resource.TestCheckResourceAttrPair("data.digitalocean_vpc_subnet.foobar", "vpc_uuid", "digitalocean_vpc.foobar", "id"),
				),
			},
		},
	})
}

func TestAccDataSourceDigitalOceanVPCSubnet_ByName(t *testing.T) {
	vpcName := acceptance.RandomTestName()
	name := acceptance.RandomTestName()
	resourceConfig := fmt.Sprintf(testAccCheckDigitalOceanVPCSubnetConfig_Basic, vpcName, name)
	dataSourceConfig := `
data "digitalocean_vpc_subnet" "foobar" {
  vpc_uuid = digitalocean_vpc.foobar.id
  name     = digitalocean_vpc_subnet.foobar.name
}
`

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: resourceConfig,
			},
			{
				Config: resourceConfig + dataSourceConfig,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanVPCSubnetExists("data.digitalocean_vpc_subnet.foobar"),
					resource.TestCheckResourceAttr("data.digitalocean_vpc_subnet.foobar", "name", name),
					resource.TestCheckResourceAttrPair("data.digitalocean_vpc_subnet.foobar", "id", "digitalocean_vpc_subnet.foobar", "id"),
					resource.TestCheckResourceAttrPair("data.digitalocean_vpc_subnet.foobar", "ip_range", "digitalocean_vpc_subnet.foobar", "ip_range"),
					resource.TestCheckResourceAttrSet("data.digitalocean_vpc_subnet.foobar", "urn"),
				),
			},
		},
	})
}

func TestAccDataSourceDigitalOceanVPCSubnet_ExpectErrors(t *testing.T) {
	name := acceptance.RandomTestName()
	config := fmt.Sprintf(testAccCheckDataSourceDigitalOceanVPCSubnetConfig_DoesNotExist, name)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      config,
				ExpectError: regexp.MustCompile(`no VPC subnet found with name`),
			},
		},
	})
}

const testAccCheckDataSourceDigitalOceanVPCSubnetConfig_DoesNotExist = `
resource "digitalocean_vpc" "foobar" {
  name   = "%s"
  region = "nyc3"
}

data "digitalocean_vpc_subnet" "foobar" {
  vpc_uuid = digitalocean_vpc.foobar.id
  name     = "does-not-exist"
}
`

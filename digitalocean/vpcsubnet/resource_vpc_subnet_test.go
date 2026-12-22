package vpcsubnet_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAccDigitalOceanVPCSubnet_Basic(t *testing.T) {
	vpcName := acceptance.RandomTestName()
	name := acceptance.RandomTestName()
	updatedName := acceptance.RandomTestName()
	createConfig := fmt.Sprintf(testAccCheckDigitalOceanVPCSubnetConfig_Basic, vpcName, name)
	updateConfig := fmt.Sprintf(testAccCheckDigitalOceanVPCSubnetConfig_Basic, vpcName, updatedName)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckDigitalOceanVPCSubnetDestroy,
		Steps: []resource.TestStep{
			{
				Config: createConfig,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanVPCSubnetExists("digitalocean_vpc_subnet.foobar"),
					resource.TestCheckResourceAttr("digitalocean_vpc_subnet.foobar", "name", name),
					resource.TestCheckResourceAttr("digitalocean_vpc_subnet.foobar", "default", "false"),
					resource.TestCheckResourceAttr("digitalocean_vpc_subnet.foobar", "type", "REGULAR"),
					resource.TestCheckResourceAttr("digitalocean_vpc_subnet.foobar", "region", "nyc3"),
					resource.TestCheckResourceAttrSet("digitalocean_vpc_subnet.foobar", "ip_range"),
					resource.TestCheckResourceAttrSet("digitalocean_vpc_subnet.foobar", "urn"),
					resource.TestCheckResourceAttrSet("digitalocean_vpc_subnet.foobar", "created_at"),
					resource.TestCheckResourceAttrPair("digitalocean_vpc_subnet.foobar", "vpc_uuid", "digitalocean_vpc.foobar", "id"),
				),
			},
			{
				Config: updateConfig,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanVPCSubnetExists("digitalocean_vpc_subnet.foobar"),
					resource.TestCheckResourceAttr("digitalocean_vpc_subnet.foobar", "name", updatedName),
					resource.TestCheckResourceAttr("digitalocean_vpc_subnet.foobar", "default", "false"),
				),
			},
		},
	})
}

func TestAccDigitalOceanVPCSubnet_IPRange(t *testing.T) {
	vpcName := acceptance.RandomTestName()
	name := acceptance.RandomTestName()
	ipRange := randomSubnetCIDR()
	config := fmt.Sprintf(testAccCheckDigitalOceanVPCSubnetConfig_IPRange, vpcName, name, ipRange)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckDigitalOceanVPCSubnetDestroy,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanVPCSubnetExists("digitalocean_vpc_subnet.foobar"),
					resource.TestCheckResourceAttr("digitalocean_vpc_subnet.foobar", "name", name),
					resource.TestCheckResourceAttr("digitalocean_vpc_subnet.foobar", "ip_range", ipRange),
					resource.TestCheckResourceAttr("digitalocean_vpc_subnet.foobar", "default", "false"),
					resource.TestCheckResourceAttr("digitalocean_vpc_subnet.foobar", "type", "REGULAR"),
				),
			},
		},
	})
}

func testAccCheckDigitalOceanVPCSubnetDestroy(s *terraform.State) error {
	client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "digitalocean_vpc_subnet" {
			continue
		}

		vpcID := rs.Primary.Attributes["vpc_uuid"]
		_, _, err := client.VPCs.GetSubnet(context.Background(), vpcID, rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("VPC subnet resource still exists")
		}
	}

	return nil
}

func testAccCheckDigitalOceanVPCSubnetExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()

		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("Not found: %s", resourceName)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("No ID set for resource: %s", resourceName)
		}

		vpcID := rs.Primary.Attributes["vpc_uuid"]
		found, _, err := client.VPCs.GetSubnet(context.Background(), vpcID, rs.Primary.ID)
		if err != nil {
			return err
		}
		if found.ID != rs.Primary.ID {
			return fmt.Errorf("Resource not found: %s : %s", resourceName, rs.Primary.ID)
		}

		return nil
	}
}

func randomSubnetCIDR() string {
	return fmt.Sprintf("172.%d.%d.0/24", 16+acctest.RandIntRange(0, 16), acctest.RandIntRange(0, 256))
}

const testAccCheckDigitalOceanVPCSubnetConfig_Basic = `
resource "digitalocean_vpc" "foobar" {
  name   = "%s"
  region = "nyc3"
}

resource "digitalocean_vpc_subnet" "foobar" {
  vpc_uuid = digitalocean_vpc.foobar.id
  name     = "%s"
}
`

const testAccCheckDigitalOceanVPCSubnetConfig_IPRange = `
resource "digitalocean_vpc" "foobar" {
  name   = "%s"
  region = "nyc3"
}

resource "digitalocean_vpc_subnet" "foobar" {
  vpc_uuid = digitalocean_vpc.foobar.id
  name     = "%s"
  ip_range = "%s"
}
`

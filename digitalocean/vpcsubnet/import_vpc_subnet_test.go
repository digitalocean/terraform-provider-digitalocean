package vpcsubnet_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAccDigitalOceanVPCSubnet_importBasic(t *testing.T) {
	resourceName := "digitalocean_vpc_subnet.foobar"
	vpcName := acceptance.RandomTestName()
	name := acceptance.RandomTestName()
	config := fmt.Sprintf(testAccCheckDigitalOceanVPCSubnetConfig_Basic, vpcName, name)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckDigitalOceanVPCSubnetDestroy,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: testAccVPCSubnetImportID(resourceName),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: false,
				ImportStateId:     "this-vpc-id-does-not-exist,this-subnet-id-does-not-exist",
				ExpectError:       regexp.MustCompile(`Please verify the ID is correct`),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: false,
				ImportStateId:     "subnet-id",
				ExpectError:       regexp.MustCompile("joined with a comma"),
			},
		},
	})
}

func testAccVPCSubnetImportID(n string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return "", fmt.Errorf("Not found: %s", n)
		}

		return fmt.Sprintf("%s,%s", rs.Primary.Attributes["vpc_uuid"], rs.Primary.ID), nil
	}
}

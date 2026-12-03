package ads_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// testADSRegion is the only public ADS region. Preview-stack runs set
// DIGITALOCEAN_ADS_TEST_REGION=tor1; never point that at production.
func testADSRegion() string {
	if r := os.Getenv("DIGITALOCEAN_ADS_TEST_REGION"); r != "" {
		return r
	}
	return "mem1"
}

func TestAccDigitalOceanADSWorkspace_Basic(t *testing.T) {
	name := acceptance.RandomTestName()
	region := testADSRegion()
	resourceName := "digitalocean_ads_workspace.foobar"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckADSWorkspaceDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(testAccADSWorkspaceConfig_Basic, region, name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckADSWorkspaceExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "region", region),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "query_instance_size", "small"),
					resource.TestCheckResourceAttr(resourceName, "status", "active"),
					resource.TestCheckResourceAttrSet(resourceName, "query_endpoint"),
					resource.TestCheckResourceAttrSet(resourceName, "owner_uuid"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: testAccADSWorkspaceImportID(resourceName),
			},
		},
	})
}

func TestAccDigitalOceanADSWorkspace_RejectsUnservedRegion(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      fmt.Sprintf(testAccADSWorkspaceConfig_Basic, "nyc3", acceptance.RandomTestName()),
				ExpectError: regexp.MustCompile(`(?s)Error creating ADS workspace in nyc3.*(404.*could not be\s+routed|400.*not in the plans\s+catalog)`),
			},
		},
	})
}

func testAccADSWorkspaceImportID(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}
		return rs.Primary.Attributes["region"] + "," + rs.Primary.ID, nil
	}
}

func testAccCheckADSWorkspaceExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()
		ws, _, err := client.ADS.GetWorkspace(context.Background(), rs.Primary.Attributes["region"], rs.Primary.ID)
		if err != nil {
			return err
		}
		if ws.UUID != rs.Primary.ID {
			return fmt.Errorf("ADS workspace not found: %s", rs.Primary.ID)
		}
		return nil
	}
}

func testAccCheckADSWorkspaceDestroy(s *terraform.State) error {
	client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "digitalocean_ads_workspace" {
			continue
		}
		_, resp, err := client.ADS.GetWorkspace(context.Background(), rs.Primary.Attributes["region"], rs.Primary.ID)
		if err != nil {
			if resp != nil && resp.StatusCode == http.StatusNotFound {
				continue
			}
			return err
		}
		return fmt.Errorf("ADS workspace %s still exists", rs.Primary.ID)
	}
	return nil
}

const testAccADSWorkspaceConfig_Basic = `
resource "digitalocean_ads_workspace" "foobar" {
  region = "%s"
  name   = "%s"
}
`

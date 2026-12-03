package ads_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// testADSDataFlowManifest returns a launch manifest whose function-chain
// tarball is already uploaded for the test account, so the data flow
// provisions without an upload. Data flow tests skip without one.
func testADSDataFlowManifest(t *testing.T) string {
	m := os.Getenv("DIGITALOCEAN_ADS_TEST_DATA_FLOW_MANIFEST")
	if m == "" {
		t.Skip("DIGITALOCEAN_ADS_TEST_DATA_FLOW_MANIFEST must be set to a launch manifest naming an uploaded tarball")
	}
	return m
}

func TestAccDigitalOceanADSDataFlow_Basic(t *testing.T) {
	manifest := testADSDataFlowManifest(t)
	name := acceptance.RandomTestName()
	region := testADSRegion()
	resourceName := "digitalocean_ads_data_flow.foobar"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckADSDataFlowDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(testAccADSDataFlowConfig, region, name, manifest, 1),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "name"),
					resource.TestCheckResourceAttr(resourceName, "desired_replicas", "1"),
					resource.TestCheckResourceAttrSet(resourceName, "state"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateIdFunc:       testAccADSDataFlowImportID(resourceName),
				ImportStateVerifyIgnore: []string{"manifest"},
			},
			{
				Config: fmt.Sprintf(testAccADSDataFlowConfig, region, name, manifest, 0),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "desired_replicas", "0"),
					resource.TestCheckResourceAttr(resourceName, "state", "paused"),
				),
			},
			{
				Config: fmt.Sprintf(testAccADSDataFlowConfig, region, name, manifest, 1),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "desired_replicas", "1"),
					resource.TestCheckResourceAttr(resourceName, "state", "active"),
				),
			},
		},
	})
}

func TestAccDataSourceDigitalOceanADSDataFlows_Basic(t *testing.T) {
	manifest := testADSDataFlowManifest(t)
	name := acceptance.RandomTestName()
	region := testADSRegion()
	resourceConfig := fmt.Sprintf(testAccADSDataFlowConfig, region, name, manifest, 1)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckADSDataFlowDestroy,
		Steps: []resource.TestStep{
			{
				Config: resourceConfig,
			},
			{
				Config: resourceConfig + testAccADSDataFlowsDataSourceConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.digitalocean_ads_data_flows.foobar", "data_flows.#", "1"),
					resource.TestCheckResourceAttrPair(
						"data.digitalocean_ads_data_flows.foobar", "data_flows.0.id",
						"digitalocean_ads_data_flow.foobar", "id",
					),
				),
			},
		},
	})
}

func testAccADSDataFlowImportID(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}
		a := rs.Primary.Attributes
		return a["region"] + "," + a["workspace_id"] + "," + rs.Primary.ID, nil
	}
}

func testAccCheckADSDataFlowDestroy(s *terraform.State) error {
	client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "digitalocean_ads_data_flow" {
			continue
		}
		a := rs.Primary.Attributes
		_, resp, err := client.ADS.GetDataFlow(context.Background(), a["region"], a["workspace_id"], rs.Primary.ID)
		if err != nil {
			if resp != nil && resp.StatusCode == http.StatusNotFound {
				continue
			}
			return err
		}
		return fmt.Errorf("ADS data flow %s still exists", rs.Primary.ID)
	}
	return testAccCheckADSWorkspaceDestroy(s)
}

const testAccADSDataFlowConfig = `
resource "digitalocean_ads_workspace" "foobar" {
  region = "%s"
  name   = "%s"
}

resource "digitalocean_ads_data_flow" "foobar" {
  region           = digitalocean_ads_workspace.foobar.region
  workspace_id     = digitalocean_ads_workspace.foobar.id
  manifest         = <<EOT
%s
EOT
  desired_replicas = %d
}
`

const testAccADSDataFlowsDataSourceConfig = `
data "digitalocean_ads_data_flows" "foobar" {
  region       = digitalocean_ads_workspace.foobar.region
  workspace_id = digitalocean_ads_workspace.foobar.id
}
`

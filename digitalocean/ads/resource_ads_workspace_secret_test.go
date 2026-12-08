package ads_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAccDigitalOceanADSWorkspaceSecret_Basic(t *testing.T) {
	name := acceptance.RandomTestName()
	region := testADSRegion()
	resourceName := "digitalocean_ads_workspace_secret.foobar"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckADSWorkspaceSecretDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(testAccADSWorkspaceSecretConfig_Data, region, name,
					`{ username = "admin", password = "secret_value" }`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "key", "db-creds"),
					resource.TestCheckResourceAttr(resourceName, "keys.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "keys.0", "password"),
					resource.TestCheckResourceAttr(resourceName, "keys.1", "username"),
					resource.TestCheckResourceAttrSet(resourceName, "version"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"data"},
			},
			{
				Config: fmt.Sprintf(testAccADSWorkspaceSecretConfig_Data, region, name,
					`{ username = "admin", password = "secret_value", token = "secret_value" }`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "keys.#", "3"),
				),
			},
		},
	})
}

func TestAccDigitalOceanADSWorkspaceSecret_WriteOnly(t *testing.T) {
	name := acceptance.RandomTestName()
	region := testADSRegion()
	resourceName := "digitalocean_ads_workspace_secret.foobar"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckADSWorkspaceSecretDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(testAccADSWorkspaceSecretConfig_WriteOnly, region, name, 1),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(resourceName, "data_wo"),
					resource.TestCheckNoResourceAttr(resourceName, "data.%"),
					resource.TestCheckResourceAttr(resourceName, "data_wo_version", "1"),
					resource.TestCheckResourceAttr(resourceName, "keys.#", "1"),
				),
			},
			{
				Config: fmt.Sprintf(testAccADSWorkspaceSecretConfig_WriteOnly, region, name, 2),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(resourceName, "data_wo"),
					resource.TestCheckResourceAttr(resourceName, "data_wo_version", "2"),
				),
			},
		},
	})
}

func testAccCheckADSWorkspaceSecretDestroy(s *terraform.State) error {
	client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "digitalocean_ads_workspace_secret" {
			continue
		}
		a := rs.Primary.Attributes
		_, resp, err := client.ADS.GetWorkspaceSecret(context.Background(), a["region"], a["workspace_id"], a["key"])
		if err != nil {
			if resp != nil && resp.StatusCode == http.StatusNotFound {
				continue
			}
			return err
		}
		return fmt.Errorf("ADS workspace secret %s still exists", rs.Primary.ID)
	}
	return nil
}

const testAccADSWorkspaceSecretConfig_Data = `
resource "digitalocean_ads_workspace" "foobar" {
  region = "%s"
  name   = "%s"
}

resource "digitalocean_ads_workspace_secret" "foobar" {
  region       = digitalocean_ads_workspace.foobar.region
  workspace_id = digitalocean_ads_workspace.foobar.id
  key          = "db-creds"
  data         = %s
}
`

const testAccADSWorkspaceSecretConfig_WriteOnly = `
resource "digitalocean_ads_workspace" "foobar" {
  region = "%s"
  name   = "%s"
}

resource "digitalocean_ads_workspace_secret" "foobar" {
  region          = digitalocean_ads_workspace.foobar.region
  workspace_id    = digitalocean_ads_workspace.foobar.id
  key             = "api-token"
  data_wo         = jsonencode({ token = "secret_value" })
  data_wo_version = %d
}
`

package insights_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAccDigitalOceanInsightsLogExportDestination_Basic(t *testing.T) {
	var destination godo.InsightsLogExportDestination
	name := acceptance.RandomTestName()
	endpoint := fmt.Sprintf("https://httpbin.org/post?acc=%s", name)
	resourceName := "digitalocean_insights_log_export_destination.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckDigitalOceanInsightsLogExportDestinationDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccDigitalOceanInsightsLogExportDestinationConfig(name, endpoint, "tenant-1", true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanInsightsLogExportDestinationExists(resourceName, &destination),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "endpoint", endpoint),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "header.#", "2"),
					resource.TestCheckResourceAttrSet(resourceName, "uuid"),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
				),
			},
			{
				Config: testAccDigitalOceanInsightsLogExportDestinationConfig(name, endpoint, "tenant-2", false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanInsightsLogExportDestinationExists(resourceName, &destination),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "header.#", "2"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"header"},
			},
		},
	})
}

func testAccCheckDigitalOceanInsightsLogExportDestinationExists(n string, destination *godo.InsightsLogExportDestination) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("not found: %s", n)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()
		found, _, err := client.Insights.GetLogExportDestination(context.Background(), rs.Primary.ID)
		if err != nil {
			return err
		}
		if found.UUID != rs.Primary.ID {
			return fmt.Errorf("destination not found")
		}
		*destination = *found
		return nil
	}
}

func testAccCheckDigitalOceanInsightsLogExportDestinationDestroy(s *terraform.State) error {
	client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "digitalocean_insights_log_export_destination" {
			continue
		}
		_, resp, err := client.Insights.GetLogExportDestination(context.Background(), rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("destination %s still exists", rs.Primary.ID)
		}
		if resp != nil && resp.StatusCode != 404 {
			return fmt.Errorf("error checking destination destroy: %s", err)
		}
	}
	return nil
}

func testAccDigitalOceanInsightsLogExportDestinationConfig(name, endpoint, orgID string, enabled bool) string {
	return fmt.Sprintf(`
resource "digitalocean_insights_log_export_destination" "test" {
  name     = %q
  endpoint = %q
  enabled  = %t

  header {
    name  = "X-Scope-OrgID"
    value = %q
  }

  header {
    name   = "Authorization"
    value  = "Bearer stage2-acc-token"
    secret = true
  }
}
`, name, endpoint, enabled, orgID)
}

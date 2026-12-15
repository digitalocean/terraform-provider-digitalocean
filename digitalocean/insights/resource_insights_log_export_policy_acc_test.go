package insights_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func testAccInsightsLogExportRegion() string {
	if region := os.Getenv("TEST_ACC_LOG_EXPORT_REGION"); region != "" {
		return region
	}
	if strings.Contains(os.Getenv("DIGITALOCEAN_API_URL"), "s2r1") {
		return "s2r1"
	}
	return "nyc3"
}

func TestAccDigitalOceanInsightsLogExportPolicy_Basic(t *testing.T) {
	var policy godo.InsightsLogExportPolicy
	destName := acceptance.RandomTestName()
	policyName := acceptance.RandomTestName()
	resourceName := "digitalocean_insights_log_export_policy.test"
	region := testAccInsightsLogExportRegion()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckDigitalOceanInsightsLogExportPolicyDestroy,
		Steps: []resource.TestStep{
			{
				// Keep the policy disabled for the whole ACC run so stage2 never
				// exports real team logs to the public httpbin endpoint.
				Config: testAccDigitalOceanInsightsLogExportPolicyConfig(destName, policyName, region, false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanInsightsLogExportPolicyExists(resourceName, &policy),
					resource.TestCheckResourceAttr(resourceName, "name", policyName),
					resource.TestCheckResourceAttr(resourceName, "region", region),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
					resource.TestCheckResourceAttrSet(resourceName, "destination_uuid"),
					resource.TestCheckResourceAttrSet(resourceName, "uuid"),
				),
			},
			{
				Config: testAccDigitalOceanInsightsLogExportPolicyConfig(destName, policyName+"-updated", region, false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanInsightsLogExportPolicyExists(resourceName, &policy),
					resource.TestCheckResourceAttr(resourceName, "name", policyName+"-updated"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckDigitalOceanInsightsLogExportPolicyExists(n string, policy *godo.InsightsLogExportPolicy) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("not found: %s", n)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()
		found, _, err := client.Insights.GetLogExportPolicy(context.Background(), rs.Primary.ID)
		if err != nil {
			return err
		}
		if found.UUID != rs.Primary.ID {
			return fmt.Errorf("policy not found")
		}
		*policy = *found
		return nil
	}
}

func testAccCheckDigitalOceanInsightsLogExportPolicyDestroy(s *terraform.State) error {
	client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "digitalocean_insights_log_export_policy" {
			continue
		}
		_, resp, err := client.Insights.GetLogExportPolicy(context.Background(), rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("policy %s still exists", rs.Primary.ID)
		}
		if resp != nil && resp.StatusCode != 404 {
			return fmt.Errorf("error checking policy destroy: %s", err)
		}
	}
	return nil
}

func testAccDigitalOceanInsightsLogExportPolicyConfig(destName, policyName, region string, enabled bool) string {
	endpoint := fmt.Sprintf("https://httpbin.org/post?acc=%s", destName)
	return fmt.Sprintf(`
resource "digitalocean_insights_log_export_destination" "dest" {
  name     = %q
  endpoint = %q
  enabled  = true

  header {
    name   = "Authorization"
    value  = "Bearer stage2-acc-token"
    secret = true
  }
}

resource "digitalocean_insights_log_export_policy" "test" {
  name             = %q
  destination_uuid = digitalocean_insights_log_export_destination.dest.id
  region           = %q
  enabled          = %t
}
`, destName, endpoint, policyName, region, enabled)
}

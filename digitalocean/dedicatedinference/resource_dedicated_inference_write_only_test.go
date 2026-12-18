package dedicatedinference_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAccDigitalOceanDedicatedInference_HuggingFaceTokenWriteOnly(t *testing.T) {
	var di godo.DedicatedInference
	name := acceptance.RandomTestName() + "-di"
	vpcUUID := testDIVPCUUID(t)
	resourceName := "digitalocean_dedicated_inference.test"
	firstToken := "hf_terraform_write_only_" + acceptance.RandomTestName()
	secondToken := "hf_terraform_write_only_" + acceptance.RandomTestName()

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckDigitalOceanDedicatedInferenceDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccDedicatedInferenceConfig_huggingFaceTokenWriteOnly(name, vpcUUID, firstToken, 1),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanDedicatedInferenceExists(resourceName, &di),
					resource.TestCheckResourceAttr(resourceName, "hugging_face_token", ""),
					resource.TestCheckResourceAttr(resourceName, "hugging_face_token_wo_version", "1"),
					testAccCheckDedicatedInferenceStateDoesNotContain(firstToken),
				),
			},
			{
				Config: testAccDedicatedInferenceConfig_huggingFaceTokenWriteOnly(name, vpcUUID, secondToken, 2),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanDedicatedInferenceExists(resourceName, &di),
					resource.TestCheckResourceAttr(resourceName, "hugging_face_token", ""),
					resource.TestCheckResourceAttr(resourceName, "hugging_face_token_wo_version", "2"),
					testAccCheckDedicatedInferenceStateDoesNotContain(secondToken),
				),
			},
		},
	})
}

func testAccCheckDedicatedInferenceStateDoesNotContain(secret string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for name, rs := range s.RootModule().Resources {
			for key, value := range rs.Primary.Attributes {
				if strings.Contains(value, secret) {
					return fmt.Errorf("%s.%s contains the write-only token", name, key)
				}
			}
		}
		return nil
	}
}

func testAccDedicatedInferenceConfig_huggingFaceTokenWriteOnly(name, vpcUUID, token string, version int) string {
	return fmt.Sprintf(`
resource "digitalocean_dedicated_inference" "test" {
  name                          = "%s"
  region                        = "%s"
  vpc_uuid                      = "%s"
  enable_public_endpoint        = true
  hugging_face_token_wo         = "%s"
  hugging_face_token_wo_version = %d

  model_deployments {
    model_slug        = "%s"
    model_provider    = "%s"
    provider_model_id = "%s"

    accelerators {
      accelerator_slug = "%s"
      scale            = 1
      type             = "%s"
    }
  }
}
`, name, testDIRegion, vpcUUID, token, version, testDIModelSlug, testDIModelProvider, testDIProviderModelID, testDIAcceleratorSlug, testDIAcceleratorType)
}

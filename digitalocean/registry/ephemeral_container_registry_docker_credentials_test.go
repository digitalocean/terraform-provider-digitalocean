package registry_test

import (
	"fmt"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccDigitalOceanContainerRegistryDockerCredentials_Ephemeral(t *testing.T) {
	name := acceptance.RandomTestName()
	registry := fmt.Sprintf(`
resource "digitalocean_container_registry" "foobar" {
  name                   = "%s"
  subscription_tier_slug = "starter"
}
`, name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.TestAccPreCheck(t) },
		ProtoV5ProviderFactories: acceptance.TestAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckDigitalOceanContainerRegistryDockerCredentialsDestroy,
		Steps: []resource.TestStep{
			{
				Config: registry,
			},
			{
				Config: registry + `
ephemeral "digitalocean_container_registry_docker_credentials" "foobar" {
  registry_name = digitalocean_container_registry.foobar.name
}

resource "terraform_data" "check" {
  provisioner "local-exec" {
    command     = "echo \"$CREDS\" | grep -q '\"registry.digitalocean.com\"'"
    environment = { CREDS = ephemeral.digitalocean_container_registry_docker_credentials.foobar.docker_credentials }
  }
}
`,
				Check: resource.TestCheckResourceAttrSet("terraform_data.check", "id"),
			},
		},
	})
}

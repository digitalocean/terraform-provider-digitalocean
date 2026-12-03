package ads_test

import (
	"fmt"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccDataSourceDigitalOceanADSWorkspaces_FilterByName(t *testing.T) {
	name := acceptance.RandomTestName()
	resourceConfig := fmt.Sprintf(testAccADSWorkspaceConfig_Basic, testADSRegion(), name)
	dataSourceConfig := `
data "digitalocean_ads_workspaces" "result" {
  region = digitalocean_ads_workspace.foobar.region

  filter {
    key    = "name"
    values = [digitalocean_ads_workspace.foobar.name]
  }
}
`

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckADSWorkspaceDestroy,
		Steps: []resource.TestStep{
			{Config: resourceConfig},
			{
				Config: resourceConfig + dataSourceConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.digitalocean_ads_workspaces.result", "workspaces.#", "1"),
					resource.TestCheckResourceAttr("data.digitalocean_ads_workspaces.result", "workspaces.0.name", name),
					resource.TestCheckResourceAttrPair("data.digitalocean_ads_workspaces.result", "workspaces.0.id", "digitalocean_ads_workspace.foobar", "id"),
				),
			},
		},
	})
}

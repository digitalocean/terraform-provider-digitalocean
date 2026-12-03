package ads_test

import (
	"fmt"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccDataSourceDigitalOceanADSWorkspace_ByIDAndName(t *testing.T) {
	name := acceptance.RandomTestName()
	resourceConfig := fmt.Sprintf(testAccADSWorkspaceConfig_Basic, testADSRegion(), name)
	dataSourceConfig := `
data "digitalocean_ads_workspace" "by_id" {
  region = digitalocean_ads_workspace.foobar.region
  id     = digitalocean_ads_workspace.foobar.id
}

data "digitalocean_ads_workspace" "by_name" {
  region = digitalocean_ads_workspace.foobar.region
  name   = digitalocean_ads_workspace.foobar.name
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
					resource.TestCheckResourceAttrPair("data.digitalocean_ads_workspace.by_id", "name", "digitalocean_ads_workspace.foobar", "name"),
					resource.TestCheckResourceAttrPair("data.digitalocean_ads_workspace.by_name", "id", "digitalocean_ads_workspace.foobar", "id"),
					resource.TestCheckResourceAttr("data.digitalocean_ads_workspace.by_id", "status", "active"),
					resource.TestCheckResourceAttrSet("data.digitalocean_ads_workspace.by_id", "query_endpoint"),
					resource.TestCheckResourceAttrSet("data.digitalocean_ads_workspace.by_id", "query_user"),
					resource.TestCheckResourceAttrSet("data.digitalocean_ads_workspace.by_id", "query_password"),
					resource.TestCheckResourceAttrSet("data.digitalocean_ads_workspace.by_name", "query_password"),
				),
			},
		},
	})
}

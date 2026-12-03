package ads_test

import (
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccDataSourceDigitalOceanADSPlans_Basic(t *testing.T) {
	resourceName := "data.digitalocean_ads_plans.all"
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(resourceName, "id", "ads-plans"),
	}
	if region := testADSRegion(); region == "mem1" {
		checks = append(checks, resource.TestCheckTypeSetElemNestedAttrs(resourceName, "plans.*", map[string]string{
			"region_slug": region,
		}))
	} else {
		// The preview environment marks every region unlisted, so ListPlans is empty.
		checks = append(checks, resource.TestCheckResourceAttr(resourceName, "plans.#", "0"))
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `data "digitalocean_ads_plans" "all" {}`,
				Check:  resource.ComposeTestCheckFunc(checks...),
			},
		},
	})
}

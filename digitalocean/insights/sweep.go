package insights

import (
	"context"
	"log"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/sweep"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func init() {
	resource.AddTestSweepers("digitalocean_insights_log_export_policy", &resource.Sweeper{
		Name: "digitalocean_insights_log_export_policy",
		F:    sweepInsightsLogExportPolicies,
	})

	resource.AddTestSweepers("digitalocean_insights_log_export_destination", &resource.Sweeper{
		Name: "digitalocean_insights_log_export_destination",
		F:    sweepInsightsLogExportDestinations,
		Dependencies: []string{
			"digitalocean_insights_log_export_policy",
		},
	})
}

func sweepInsightsLogExportPolicies(region string) error {
	meta, err := sweep.SharedConfigForRegion(region)
	if err != nil {
		return err
	}

	client := meta.(*config.CombinedConfig).GodoClient()

	page := 1
	for {
		list, _, err := client.Insights.ListLogExportPolicies(context.Background(), &godo.InsightsLogExportPolicyListOptions{
			Page:    page,
			PerPage: 100,
		})
		if err != nil {
			return err
		}

		for _, p := range list.Policies {
			if strings.HasPrefix(p.Name, sweep.TestNamePrefix) {
				log.Printf("[DEBUG] Destroying Insights log export policy %s", p.Name)
				if _, err := client.Insights.DeleteLogExportPolicy(context.Background(), p.UUID); err != nil {
					return err
				}
			}
		}

		if list.Pagination == nil || list.Pagination.Page >= list.Pagination.Pages {
			break
		}
		page++
	}

	return nil
}

func sweepInsightsLogExportDestinations(region string) error {
	meta, err := sweep.SharedConfigForRegion(region)
	if err != nil {
		return err
	}

	client := meta.(*config.CombinedConfig).GodoClient()

	page := 1
	for {
		list, _, err := client.Insights.ListLogExportDestinations(context.Background(), &godo.InsightsLogExportDestinationListOptions{
			Page:    page,
			PerPage: 100,
		})
		if err != nil {
			return err
		}

		for _, dest := range list.Destinations {
			if strings.HasPrefix(dest.Name, sweep.TestNamePrefix) {
				log.Printf("[DEBUG] Destroying Insights log export destination %s", dest.Name)
				if _, err := client.Insights.DeleteLogExportDestination(context.Background(), dest.UUID); err != nil {
					return err
				}
			}
		}

		if list.Pagination == nil || list.Pagination.Page >= list.Pagination.Pages {
			break
		}
		page++
	}

	return nil
}

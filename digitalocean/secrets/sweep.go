package secrets

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/sweep"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func init() {
	resource.AddTestSweepers("digitalocean_secret", &resource.Sweeper{
		Name: "digitalocean_secret",
		F:    sweepSecrets,
	})
}

// sweepSecrets deletes the acceptance test secrets that a failed run left
// behind. The API soft-deletes, so a swept secret keeps its name reserved
// until the API purges it.
func sweepSecrets(region string) error {
	meta, err := sweep.SharedConfigForRegion(region)
	if err != nil {
		return err
	}

	client := meta.(*config.CombinedConfig).GodoClient()
	ctx := context.Background()

	page := 1
	for {
		list, resp, err := client.Secrets.List(ctx, &godo.ListOptions{Page: page, PerPage: 100})
		if err != nil {
			return err
		}

		for _, secret := range list.Secrets {
			if !strings.HasPrefix(secret.Name, sweep.TestNamePrefix) || secret.DeleteRequestedAt != nil {
				continue
			}

			log.Printf("[DEBUG] Deleting secret %s in %s", secret.Name, secret.Region)
			if delResp, err := client.Secrets.Delete(ctx, secret.Name, secret.Region); err != nil {
				if delResp != nil && delResp.Response != nil && (delResp.StatusCode == http.StatusNotFound || delResp.StatusCode == http.StatusConflict) {
					continue
				}
				return fmt.Errorf("deleting secret %s: %w", secret.Name, err)
			}
		}

		if resp == nil || resp.Links == nil || resp.Links.IsLastPage() {
			break
		}
		next, err := resp.Links.CurrentPage()
		if err != nil {
			return err
		}
		page = next + 1
	}

	return nil
}

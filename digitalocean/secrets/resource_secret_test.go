package secrets_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// These tests need Terraform 1.11 or later, because the secret values are
// write-only, and 1.10 or later for the ephemeral resource. Set
// DIGITALOCEAN_TEST_SECRETS_REGION to run them in a region other than nyc3.
//
// Deleting a secret is a soft delete that keeps its name reserved, so every
// test uses a random name, and the sweeper deletes the ones left behind.

func testAccSecretsRegion() string {
	if region := os.Getenv("DIGITALOCEAN_TEST_SECRETS_REGION"); region != "" {
		return region
	}
	return "nyc3"
}

func TestAccDigitalOceanSecret_basic(t *testing.T) {
	name := acceptance.RandomTestName()
	region := testAccSecretsRegion()
	first := acceptance.RandomTestName("first-password")
	second := acceptance.RandomTestName("second-password")
	resourceName := "digitalocean_secret.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.TestAccPreCheck(t) },
		ProtoV5ProviderFactories: acceptance.TestAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckDigitalOceanSecretDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccSecretConfig(name, region, first, 1),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "region", region),
					resource.TestCheckResourceAttr(resourceName, "id", region+","+name),
					resource.TestCheckResourceAttr(resourceName, "values_wo_version", "1"),
					resource.TestCheckResourceAttr(resourceName, "version", "1"),
					resource.TestCheckResourceAttrSet(resourceName, "created_at"),
					resource.TestCheckResourceAttrSet(resourceName, "updated_at"),
					// The write-only values are not in state at all.
					resource.TestCheckNoResourceAttr(resourceName, "values_wo.%"),
					testAccCheckDigitalOceanSecretValues(name, region, map[string]string{"username": "app", "password": first}),
					testAccCheckStateDoesNotContain(first),
				),
			},
			{
				// Changing the value without changing values_wo_version is not
				// a change Terraform can see, so nothing happens.
				Config:   testAccSecretConfig(name, region, second, 1),
				PlanOnly: true,
			},
			{
				Config: testAccSecretConfig(name, region, second, 2),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "values_wo_version", "2"),
					resource.TestCheckResourceAttr(resourceName, "version", "2"),
					testAccCheckDigitalOceanSecretValues(name, region, map[string]string{"username": "app", "password": second}),
					testAccCheckStateDoesNotContain(first),
					testAccCheckStateDoesNotContain(second),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				// The provider never stores the values or their version.
				ImportStateVerifyIgnore: []string{"values_wo_version"},
			},
		},
	})
}

func TestAccDigitalOceanSecret_ephemeral(t *testing.T) {
	sourceName := acceptance.RandomTestName("source")
	copyName := acceptance.RandomTestName("copy")
	region := testAccSecretsRegion()
	password := acceptance.RandomTestName("shared-password")
	values := map[string]string{"username": "app", "password": password}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.TestAccPreCheck(t) },
		ProtoV5ProviderFactories: acceptance.TestAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckDigitalOceanSecretDestroy,
		Steps: []resource.TestStep{
			{
				// The secret must exist before a configuration can read it,
				// because ephemeral resources are opened during the plan.
				Config: testAccSecretSourceConfig(sourceName, region, password),
				Check:  testAccCheckDigitalOceanSecretValues(sourceName, region, values),
			},
			{
				// Read the first secret ephemerally and write it into a second
				// one. The values pass from one write-only argument to another
				// without being stored.
				Config: testAccSecretSourceConfig(sourceName, region, password) + fmt.Sprintf(`
ephemeral "digitalocean_secret" "source" {
  name   = digitalocean_secret.source.name
  region = digitalocean_secret.source.region
}

resource "digitalocean_secret" "copy" {
  name   = "%s"
  region = "%s"

  values_wo         = ephemeral.digitalocean_secret.source.values
  values_wo_version = 1
}
`, copyName, region),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanSecretValues(copyName, region, values),
					resource.TestCheckNoResourceAttr("digitalocean_secret.copy", "values_wo.%"),
					testAccCheckStateDoesNotContain(password),
				),
			},
		},
	})
}

func TestAccDigitalOceanSecret_alreadyExists(t *testing.T) {
	name := acceptance.RandomTestName()
	region := testAccSecretsRegion()
	password := acceptance.RandomTestName("password")

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.TestAccPreCheck(t) },
		ProtoV5ProviderFactories: acceptance.TestAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckDigitalOceanSecretDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccSecretConfig(name, region, password, 1),
			},
			{
				// A second resource with the name of the first.
				Config: testAccSecretConfig(name, region, password, 1) + fmt.Sprintf(`
resource "digitalocean_secret" "duplicate" {
  name              = "%s"
  region            = "%s"
  values_wo         = { password = "%s" }
  values_wo_version = 1
}
`, name, region, password),
				ExpectError: regexp.MustCompile(`Secret already exists`),
			},
		},
	})
}

// Destroying a secret soft-deletes it and keeps its name reserved, so creating
// the same name again must fail with an explanation instead of restoring the
// old values.
func TestAccDigitalOceanSecret_recreateAfterDestroy(t *testing.T) {
	name := acceptance.RandomTestName()
	region := testAccSecretsRegion()
	password := acceptance.RandomTestName("password")
	config := testAccSecretConfig(name, region, password, 1)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.TestAccPreCheck(t) },
		ProtoV5ProviderFactories: acceptance.TestAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckDigitalOceanSecretDestroy,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			{
				Config:  config,
				Destroy: true,
			},
			{
				Config:      config,
				ExpectError: regexp.MustCompile(`Secret is scheduled for deletion`),
			},
		},
	})
}

// A secret name can contain slashes. They are escaped in the URL path of every
// call, so this goes through create, read, update, import, and delete.
func TestAccDigitalOceanSecret_nameWithSlashes(t *testing.T) {
	name := acceptance.RandomTestName() + "/team/db"
	region := testAccSecretsRegion()
	first := acceptance.RandomTestName("first-password")
	second := acceptance.RandomTestName("second-password")
	resourceName := "digitalocean_secret.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.TestAccPreCheck(t) },
		ProtoV5ProviderFactories: acceptance.TestAccProtoV5ProviderFactories,
		CheckDestroy:             testAccCheckDigitalOceanSecretDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccSecretConfig(name, region, first, 1),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "id", region+","+name),
					resource.TestCheckResourceAttr(resourceName, "version", "1"),
					testAccCheckDigitalOceanSecretValues(name, region, map[string]string{"username": "app", "password": first}),
				),
			},
			{
				// The update goes through the escaped path as well.
				Config: testAccSecretConfig(name, region, second, 2),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "version", "2"),
					testAccCheckDigitalOceanSecretValues(name, region, map[string]string{"username": "app", "password": second}),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"values_wo_version"},
			},
		},
	})
}

func testAccSecretConfig(name, region, password string, version int) string {
	return fmt.Sprintf(`
resource "digitalocean_secret" "test" {
  name   = "%s"
  region = "%s"

  values_wo = {
    username = "app"
    password = "%s"
  }
  values_wo_version = %d
}
`, name, region, password, version)
}

func testAccSecretSourceConfig(name, region, password string) string {
	return fmt.Sprintf(`
resource "digitalocean_secret" "source" {
  name   = "%s"
  region = "%s"

  values_wo = {
    username = "app"
    password = "%s"
  }
  values_wo_version = 1
}
`, name, region, password)
}

// testAccCheckDigitalOceanSecretValues reads the secret from the API and
// compares its values, which Terraform does not hold.
func testAccCheckDigitalOceanSecretValues(name, region string, want map[string]string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()

		secret, _, err := client.Secrets.Get(context.Background(), name, region)
		if err != nil {
			return fmt.Errorf("reading secret %q: %w", name, err)
		}
		if secret.DeleteRequestedAt != nil {
			return fmt.Errorf("secret %q is scheduled for deletion", name)
		}
		if !reflect.DeepEqual(secret.Values, want) {
			return fmt.Errorf("the API has different values for secret %q than the configuration wrote", name)
		}
		return nil
	}
}

// testAccCheckStateDoesNotContain fails if the value appears anywhere in state.
func testAccCheckStateDoesNotContain(value string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if value == "" {
			return fmt.Errorf("the value to look for is empty")
		}

		for resourceName, rs := range s.RootModule().Resources {
			if rs.Primary == nil {
				continue
			}
			for attribute, got := range rs.Primary.Attributes {
				if strings.Contains(got, value) {
					return fmt.Errorf("secret value found in state at %s.%s", resourceName, attribute)
				}
			}
		}
		return nil
	}
}

// testAccCheckDigitalOceanSecretDestroy accepts a secret that is gone or
// scheduled for deletion, since the API soft-deletes.
func testAccCheckDigitalOceanSecretDestroy(s *terraform.State) error {
	client := acceptance.TestAccProvider.Meta().(*config.CombinedConfig).GodoClient()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "digitalocean_secret" {
			continue
		}

		secret, resp, err := client.Secrets.Get(context.Background(), rs.Primary.Attributes["name"], rs.Primary.Attributes["region"])
		if err != nil {
			if resp != nil && resp.Response != nil && resp.StatusCode == http.StatusNotFound {
				continue
			}
			return fmt.Errorf("checking secret %q: %w", rs.Primary.ID, err)
		}
		if secret.DeleteRequestedAt == nil {
			return fmt.Errorf("secret %q still exists", rs.Primary.ID)
		}
	}
	return nil
}

package database_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/acceptance"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAccDigitalOceanDatabaseLogsinkRsyslog_ClientKeyWriteOnly(t *testing.T) {
	var logsink godo.DatabaseLogsink
	clusterName := acceptance.RandomTestName()
	logsinkName := acceptance.RandomTestName()
	certificate, key := testAccGenerateClientCertificate(t)
	keyLine := strings.Split(key, "\n")[1]
	resourceName := "digitalocean_database_logsink_rsyslog.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { acceptance.TestAccPreCheck(t) },
		ProviderFactories: acceptance.TestAccProviderFactories,
		CheckDestroy:      testAccCheckDigitalOceanDatabaseLogsinkDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(testAccCheckDigitalOceanDatabaseLogsinkRsyslogConfigClientKeyWriteOnly, clusterName, logsinkName, certificate, certificate, key),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDigitalOceanDatabaseLogsinkExists(resourceName, &logsink),
					resource.TestCheckNoResourceAttr(resourceName, "client_key"),
					resource.TestCheckResourceAttr(resourceName, "client_key_wo_version", "1"),
					testAccCheckDigitalOceanDatabaseLogsinkClientKey(&logsink, key),
					testAccCheckStateDoesNotContain(&keyLine),
				),
			},
		},
	})
}

// testAccCheckDigitalOceanDatabaseLogsinkClientKey confirms the write-only key
// reached the API when the API returns it; some API versions redact it.
func testAccCheckDigitalOceanDatabaseLogsinkClientKey(logsink *godo.DatabaseLogsink, key string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if logsink.Config == nil || logsink.Config.Key == "" {
			return nil
		}
		if strings.TrimSpace(logsink.Config.Key) != strings.TrimSpace(key) {
			return fmt.Errorf("the API returned a different client key than the one configured with client_key_wo")
		}
		return nil
	}
}

func testAccGenerateClientCertificate(t *testing.T) (string, string) {
	t.Helper()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generating private key: %s", err)
	}

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "terraform-acceptance-test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	if err != nil {
		t.Fatalf("creating certificate: %s", err)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatalf("marshalling private key: %s", err)
	}

	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER})
	key := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})

	return strings.TrimSpace(string(certificate)), strings.TrimSpace(string(key))
}

const testAccCheckDigitalOceanDatabaseLogsinkRsyslogConfigClientKeyWriteOnly = `
resource "digitalocean_database_cluster" "test" {
  name       = "%s"
  engine     = "pg"
  version    = "17"
  size       = "db-s-1vcpu-1gb"
  region     = "nyc1"
  node_count = 1
}

resource "digitalocean_database_logsink_rsyslog" "test" {
  cluster_id = digitalocean_database_cluster.test.id
  name       = "%s"
  server     = "192.168.1.100"
  port       = 6514
  tls        = true

  ca_cert               = %q
  client_cert           = %q
  client_key_wo         = %q
  client_key_wo_version = 1
}
`

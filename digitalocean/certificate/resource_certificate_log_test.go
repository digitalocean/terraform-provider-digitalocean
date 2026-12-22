package certificate

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestCertificateCreateDoesNotLogPrivateKey(t *testing.T) {
	const privateKey = "-----BEGIN PRIVATE KEY-----\nFAKE_PRIVATE_KEY_CANARY\n-----END PRIVATE KEY-----"

	t.Setenv("TF_LOG", "DEBUG")
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(io.Discard) })

	var received string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received += string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"certificate":{"id":"cert-1","name":"canary-cert","state":"pending"}}`))
	}))
	defer srv.Close()

	combined, err := (&config.Config{Token: "test", APIEndpoint: srv.URL}).Client()
	if err != nil {
		t.Fatal(err)
	}

	d := schema.TestResourceDataRaw(t, ResourceDigitalOceanCertificate().Schema, map[string]interface{}{
		"name":             "canary-cert",
		"type":             "custom",
		"private_key":      privateKey,
		"leaf_certificate": "FAKE_LEAF_CERT",
	})

	// A cancelled context stops the wait for "verified" right after the create call.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = resourceDigitalOceanCertificateCreate(ctx, d, combined)

	if !strings.Contains(received, "FAKE_PRIVATE_KEY_CANARY") {
		t.Fatalf("API did not receive the private key; body: %s", received)
	}
	if strings.Contains(logs.String(), "FAKE_PRIVATE_KEY_CANARY") {
		t.Fatalf("debug log contains the private key:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), "Certificate Create") {
		t.Fatalf("certificate create log line missing:\n%s", logs.String())
	}
}

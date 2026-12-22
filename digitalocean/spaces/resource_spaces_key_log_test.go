package spaces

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

func TestSpacesKeyCreateDoesNotLogSecretKey(t *testing.T) {
	const secretKey = "FAKE_SPACES_SECRET_CANARY"

	t.Setenv("TF_LOG", "DEBUG")
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(io.Discard) })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"key":{"name":"canary-key","access_key":"FAKE_ACCESS_KEY","secret_key":"` + secretKey + `","grants":[]}}`))
	}))
	defer srv.Close()

	combined, err := (&config.Config{Token: "test", APIEndpoint: srv.URL}).Client()
	if err != nil {
		t.Fatal(err)
	}

	d := schema.TestResourceDataRaw(t, ResourceDigitalOceanSpacesKey().Schema, map[string]interface{}{
		"name": "canary-key",
	})
	if diags := resourceDigitalOceanSpacesKeyCreate(context.Background(), d, combined); diags.HasError() {
		t.Fatalf("create failed: %v", diags)
	}

	if got := d.Get("secret_key").(string); got != secretKey {
		t.Fatalf("secret_key not set from the response; got %q", got)
	}
	if strings.Contains(logs.String(), secretKey) {
		t.Fatalf("debug log contains the Spaces secret key:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), `"canary-key"`) {
		t.Fatalf("response body should still be logged:\n%s", logs.String())
	}
}

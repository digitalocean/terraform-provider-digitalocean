package droplet

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/stretchr/testify/assert"
)

func TestWaitForDropletDestroy_UsesDeleteTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"droplet":{"id":1,"status":"active","region":{"slug":"nyc3"},"image":{"id":1},"size":{}}}`))
	}))
	defer server.Close()
	meta, err := (&config.Config{Token: "test", APIEndpoint: server.URL}).Client()
	if !assert.NoError(t, err) {
		return
	}

	resource := ResourceDigitalOceanDroplet()
	resource.Timeouts.Delete = new(time.Duration)
	*resource.Timeouts.Delete = time.Second
	d := resource.Data(nil)
	d.SetId("1")

	start := time.Now()
	_, err = waitForDropletDestroy(context.Background(), d, meta)

	assert.Error(t, err)
	assert.Less(t, time.Since(start), 30*time.Second)
}

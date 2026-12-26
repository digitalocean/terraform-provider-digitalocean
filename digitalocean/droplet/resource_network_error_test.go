package droplet_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/droplet"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The response to the deletion is lost, but the Droplet is gone afterwards.
func TestDropletDeleteNetworkError(t *testing.T) {
	var deleted atomic.Bool
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if deleted.Load() {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"id":"not_found","message":"not found"}`)
			return
		}
		fmt.Fprint(w, `{"droplet":{"id":1,"status":"off","locked":false,"region":{"slug":"nyc3"},"size":{"slug":"s-1vcpu-1gb"},"image":{"id":1},"networks":{}}}`)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deleted.Store(true)
			panic(http.ErrAbortHandler)
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	meta, err := (&config.Config{Token: "token", APIEndpoint: server.URL}).Client()
	if err != nil {
		t.Fatal(err)
	}
	r := droplet.ResourceDigitalOceanDroplet()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{})
	d.SetId("1")

	diags := r.DeleteContext(context.Background(), d, meta)

	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
}

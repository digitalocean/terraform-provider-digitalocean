package config

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/digitalocean/godo"
)

func TestHasSecretBody(t *testing.T) {
	cases := []struct {
		method, path string
		want         bool
	}{
		{http.MethodPost, "/v2/microvms/checkpoints", true},
		{http.MethodPost, "/v2/dedicated-inferences", true},
		{http.MethodPatch, "/v2/dedicated-inferences/di-1", true},
		{http.MethodPost, "/v2/action-gateway/provider-credentials", true},
		{http.MethodPatch, "/v2/action-gateway/provider-credentials/pc-1", true},
		{http.MethodPost, "/v2/action-gateway/mcp-servers", true},
		{http.MethodPost, "/v2/gen-ai/custom_models/import", true},
		{http.MethodPost, "/v2/partner_network_connect/attachments/", true},
		{http.MethodGet, "/v2/dedicated-inferences/di-1", false},
		{http.MethodGet, "/v2/partner_network_connect/attachments", false},
		{http.MethodPatch, "/v2/partner_network_connect/attachments/pa-1", false},
		{http.MethodPost, "/v2/dedicated-inferences/di-1/tokens", false},
		{http.MethodPatch, "/v2/action-gateway/mcp-servers/mcp-1", false},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "https://api.digitalocean.com"+c.path, nil)
		if got := hasSecretBody(req); got != c.want {
			t.Errorf("%s %s: hasSecretBody = %v, expected %v", c.method, c.path, got, c.want)
		}
	}
}

func TestClientDoesNotLogPartnerAttachmentCreateBody(t *testing.T) {
	const authKey = "s3cret-bgp-auth-key"

	t.Setenv("TF_LOG", "DEBUG")
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(io.Discard) })

	var received string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"partner_attachment":{"id":"pa-1","state":"CREATING"}}`))
	}))
	defer srv.Close()

	combined, err := (&Config{Token: "test", APIEndpoint: srv.URL}).Client()
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = combined.GodoClient().PartnerAttachment.Create(context.Background(), &godo.PartnerAttachmentCreateRequest{
		Name: "pa",
		BGP:  godo.BGP{PeerRouterIP: "169.254.100.6/29", AuthKey: authKey},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(received, authKey) {
		t.Fatalf("API did not receive the auth key; body: %s", received)
	}
	if strings.Contains(logs.String(), authKey) {
		t.Fatalf("debug log contains the BGP auth key:\n%s", logs.String())
	}
}

func TestClientDoesNotLogCheckpointCreateBody(t *testing.T) {
	const password = "s3cret-registry-password"

	t.Setenv("TF_LOG", "DEBUG")
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(io.Discard) })

	var received string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"checkpoint":{"id":"cp-1","status":"CREATING"}}`))
	}))
	defer srv.Close()

	combined, err := (&Config{Token: "test", APIEndpoint: srv.URL}).Client()
	if err != nil {
		t.Fatal(err)
	}
	client := combined.GodoClient()

	_, _, err = client.MicroVMs.CreateCheckpointFromImage(context.Background(), &godo.MicroVMCheckpointFromImageCreateRequest{
		Region: "nyc3",
		Source: &godo.MicroVMCheckpointImageSource{
			OCIRef:             "registry.example.com/app:1",
			RegistryCredential: &godo.MicroVMRegistryCredential{Username: "robot", Password: password},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(received, password) {
		t.Fatalf("API did not receive the password; body: %s", received)
	}
	if strings.Contains(logs.String(), password) {
		t.Fatalf("debug log contains the registry password:\n%s", logs.String())
	}

	if _, _, err := client.MicroVMs.GetCheckpoint(context.Background(), "cp-1"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), `"CREATING"`) {
		t.Fatalf("other requests should still be dumped in full; log:\n%s", logs.String())
	}
}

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

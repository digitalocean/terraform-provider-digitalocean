package config

import (
	"log"
	"net/http"
	"strings"
)

// unloggedBodyTransport keeps requests whose bodies carry secrets out of the
// SDK's debug dumps, which print full request and response bodies with no
// redaction.
type unloggedBodyTransport struct {
	logged   http.RoundTripper
	unlogged http.RoundTripper
}

func (t *unloggedBodyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !hasSecretBody(req) {
		return t.logged.RoundTrip(req)
	}
	log.Printf("[DEBUG] DigitalOcean API Request: %s %s (body not logged)", req.Method, req.URL.Path)
	resp, err := t.unlogged.RoundTrip(req)
	if err == nil {
		log.Printf("[DEBUG] DigitalOcean API Response: %s %s: %s (body not logged)", req.Method, req.URL.Path, resp.Status)
	}
	return resp, err
}

// hasSecretBody reports whether req can carry a registry password: creating a
// MicroVM checkpoint from an image.
func hasSecretBody(req *http.Request) bool {
	return req.Method == http.MethodPost &&
		strings.HasSuffix(strings.TrimSuffix(req.URL.Path, "/"), "/v2/microvms/checkpoints")
}

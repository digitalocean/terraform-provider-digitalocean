package config

import (
	"log"
	"net/http"
	"regexp"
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

var secretBodyRequests = []struct {
	method string
	path   *regexp.Regexp
}{
	{http.MethodPost, regexp.MustCompile(`/v2/microvms/checkpoints$`)},
	{http.MethodPost, regexp.MustCompile(`/v2/dedicated-inferences$`)},
	{http.MethodPatch, regexp.MustCompile(`/v2/dedicated-inferences/[^/]+$`)},
	{http.MethodPost, regexp.MustCompile(`/v2/action-gateway/provider-credentials$`)},
	{http.MethodPatch, regexp.MustCompile(`/v2/action-gateway/provider-credentials/[^/]+$`)},
	{http.MethodPost, regexp.MustCompile(`/v2/action-gateway/mcp-servers$`)},
	{http.MethodPost, regexp.MustCompile(`/v2/gen-ai/custom_models/import$`)},
	{http.MethodPost, regexp.MustCompile(`/v2/partner_network_connect/attachments$`)},
}

// hasSecretBody reports whether req can carry a secret: a registry password,
// HuggingFace token, provider API key or client secret, or BGP auth key.
func hasSecretBody(req *http.Request) bool {
	path := strings.TrimSuffix(req.URL.Path, "/")
	for _, r := range secretBodyRequests {
		if req.Method == r.method && r.path.MatchString(path) {
			return true
		}
	}
	return false
}

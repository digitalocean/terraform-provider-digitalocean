package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/logging"
)

// unloggedBodyTransport keeps requests whose bodies carry secrets out of the debug dumps.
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
	// Secrets carry their values in the create and update request, and in the
	// response to a read. A secret's name can contain slashes, which the URL
	// path shows unescaped.
	{http.MethodPost, regexp.MustCompile(`/v2/security/secrets$`)},
	{http.MethodPut, regexp.MustCompile(`/v2/security/secrets/.+$`)},
	{http.MethodGet, regexp.MustCompile(`/v2/security/secrets/.+$`)},
}

// hasSecretBody reports whether the body of req, or of its response, can carry
// a secret: a registry password, HuggingFace token, provider API key or client
// secret, BGP auth key, or the values of a Secrets Manager secret.
func hasSecretBody(req *http.Request) bool {
	path := strings.TrimSuffix(req.URL.Path, "/")
	for _, r := range secretBodyRequests {
		if req.Method == r.method && r.path.MatchString(path) {
			return true
		}
	}
	return false
}

// redactingLogTransport dumps requests and responses at DEBUG with secret JSON fields masked.
type redactingLogTransport struct {
	name      string
	transport http.RoundTripper
}

func (t *redactingLogTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !logging.IsDebugOrHigher() {
		return t.transport.RoundTrip(req)
	}

	log.Printf("[DEBUG] "+logReqMsg, t.name, dumpRequest(req))

	resp, err := t.transport.RoundTrip(req)
	if err != nil {
		return resp, err
	}

	log.Printf("[DEBUG] "+logRespMsg, t.name, dumpResponse(resp))

	return resp, nil
}

const logReqMsg = `%s API Request Details:
---[ REQUEST ]---------------------------------------
%s
-----------------------------------------------------`

const logRespMsg = `%s API Response Details:
---[ RESPONSE ]--------------------------------------
%s
-----------------------------------------------------`

const redacted = "[REDACTED]"

func dumpRequest(req *http.Request) string {
	head, err := httputil.DumpRequestOut(req, false)
	if err != nil {
		return fmt.Sprintf("(request not logged: %s)", err)
	}
	if req.Body == nil || req.Body == http.NoBody {
		return string(head)
	}
	if req.GetBody == nil {
		return string(head) + "(body not logged)"
	}
	rc, err := req.GetBody()
	if err != nil {
		return string(head) + "(body not logged)"
	}
	defer rc.Close()
	body, err := io.ReadAll(rc)
	if err != nil {
		return string(head) + "(body not logged)"
	}
	return string(head) + redactBody(body)
}

func dumpResponse(resp *http.Response) string {
	head, err := httputil.DumpResponse(resp, false)
	if err != nil {
		return fmt.Sprintf("(response not logged: %s)", err)
	}
	if resp.Body == nil || resp.Body == http.NoBody {
		return string(head)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		resp.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), errReader{err}))
		return string(head) + "(body not logged)"
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return string(head) + redactBody(body)
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

func redactBody(body []byte) string {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return ""
	}

	var v interface{}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return "(non-JSON body not logged)"
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return "(non-JSON body not logged)"
	}

	redactValue(v, "")

	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(v); err != nil {
		return "(body not logged)"
	}
	return strings.TrimSuffix(out.String(), "\n")
}

var secretFieldName = regexp.MustCompile(`(?i)password|secret|token|private_key|api_key|auth_key|access_key|key_data|user_data|uri$|^auth$`)

func redactValue(v interface{}, parent string) {
	switch v := v.(type) {
	case map[string]interface{}:
		for k, val := range v {
			if isSecretField(v, k, val, parent) {
				v[k] = redacted
				continue
			}
			redactValue(val, k)
		}
	case []interface{}:
		for i, e := range v {
			if s, ok := e.(string); ok && hasURLPassword(s) {
				v[i] = redacted
				continue
			}
			redactValue(e, parent)
		}
	}
}

func isSecretField(m map[string]interface{}, key string, val interface{}, parent string) bool {
	switch val := val.(type) {
	case nil, bool, json.Number:
		return false
	case string:
		if val == "" {
			return false
		}
		if hasURLPassword(val) {
			return true
		}
		switch key {
		case "key":
			return parent == "namespace" || parent == "config"
		case "value":
			return m["type"] == "SECRET"
		case "url":
			return parent == "slack" || parent == "slack_webhooks"
		}
	}
	return secretFieldName.MatchString(key)
}

func hasURLPassword(s string) bool {
	if !strings.Contains(s, "://") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.User == nil {
		return false
	}
	_, ok := u.User.Password()
	return ok
}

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
		{http.MethodPost, "/v2/security/secrets", true},
		{http.MethodPut, "/v2/security/secrets/db", true},
		{http.MethodPut, "/v2/security/secrets/team/app/db", true},
		{http.MethodGet, "/v2/security/secrets/db", true},
		{http.MethodGet, "/v2/security/secrets/team/app/db", true},
		{http.MethodGet, "/v2/security/secrets", false},
		{http.MethodDelete, "/v2/security/secrets/db", false},
		{http.MethodPost, "/v2/security/secrets/db/restore", false},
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

func TestRedactBody(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		secrets []string
		kept    []string
	}{
		{
			name:    "spaces key",
			body:    `{"key":{"name":"k1","access_key":"DO00CANARYACCESS","secret_key":"canary-spaces-secret"}}`,
			secrets: []string{"DO00CANARYACCESS", "canary-spaces-secret"},
			kept:    []string{`"k1"`},
		},
		{
			name:    "certificate",
			body:    `{"name":"cert","type":"custom","private_key":"-----BEGIN PRIVATE KEY-----canary","leaf_certificate":"-----BEGIN CERTIFICATE-----"}`,
			secrets: []string{"BEGIN PRIVATE KEY"},
			kept:    []string{"BEGIN CERTIFICATE", `"custom"`},
		},
		{
			name:    "database connection",
			body:    `{"database":{"id":"db-1","num_nodes":2,"connection":{"uri":"postgresql://doadmin:canary-db-pass@host:25060/defaultdb","host":"host","password":"canary-db-pass"},"users":[{"name":"u","password":"canary-user-pass"}]}}`,
			secrets: []string{"canary-db-pass", "canary-user-pass"},
			kept:    []string{`"db-1"`, `"num_nodes": 2`, `"host"`},
		},
		{
			name:    "kubernetes credentials",
			body:    `{"server":"https://k8s","certificate_authority_data":"Q0E=","client_key_data":"canary-client-key","token":"canary-k8s-token"}`,
			secrets: []string{"canary-client-key", "canary-k8s-token"},
			kept:    []string{"https://k8s", "Q0E="},
		},
		{
			name:    "registry docker credentials",
			body:    `{"auths":{"registry.digitalocean.com":{"auth":"canary-docker-auth"}}}`,
			secrets: []string{"canary-docker-auth"},
			kept:    []string{"registry.digitalocean.com"},
		},
		{
			name:    "app env and log destinations",
			body:    `{"spec":{"envs":[{"key":"API_KEY","value":"canary-env-secret","type":"SECRET"},{"key":"MODE","value":"prod","type":"GENERAL"}],"log_destinations":[{"datadog":{"api_key":"canary-dd-key"}},{"open_search":{"endpoint":"https://admin:canary-os-pass@os.example.com"}}]},"alerts":[{"slack_webhooks":[{"url":"https://hooks.slack.com/canary-app-hook","channel":"ops"}]}]}`,
			secrets: []string{"canary-env-secret", "canary-dd-key", "canary-os-pass", "canary-app-hook"},
			kept:    []string{`"API_KEY"`, `"prod"`, `"ops"`},
		},
		{
			name:    "monitoring alert slack",
			body:    `{"alerts":{"email":["a@example.com"],"slack":[{"channel":"ops","url":"https://hooks.slack.com/canary-alert-hook"}]},"links":{"pages":{"next":"https://api.digitalocean.com/v2/x?page=2"}}}`,
			secrets: []string{"canary-alert-hook"},
			kept:    []string{"a@example.com", "page=2"},
		},
		{
			name:    "droplet user data",
			body:    `{"name":"web","user_data":"#!/bin/bash\nexport TOKEN=canary-user-data","max_tokens":512}`,
			secrets: []string{"canary-user-data"},
			kept:    []string{`"web"`, `"max_tokens": 512`},
		},
		{
			name:    "functions namespace key",
			body:    `{"namespace":{"uuid":"ns-1","key":"canary-fn-key"}}`,
			secrets: []string{"canary-fn-key"},
			kept:    []string{`"ns-1"`},
		},
		{
			name:    "database logsink",
			body:    `{"sink":{"sink_name":"s1","config":{"server":"logs.example.com","port":514,"cert":"PUBLIC-CERT","key":"canary-logsink-key"}}}`,
			secrets: []string{"canary-logsink-key"},
			kept:    []string{"logs.example.com", "PUBLIC-CERT", `"port": 514`},
		},
		{
			name:    "kubeconfig yaml",
			body:    "apiVersion: v1\nusers:\n- user:\n    token: canary-kubeconfig-token\n",
			secrets: []string{"canary-kubeconfig-token"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := redactBody([]byte(c.body))
			for _, s := range c.secrets {
				if strings.Contains(got, s) {
					t.Errorf("redacted body contains %q:\n%s", s, got)
				}
			}
			for _, s := range c.kept {
				if !strings.Contains(got, s) {
					t.Errorf("redacted body lost %q:\n%s", s, got)
				}
			}
		})
	}
}

func TestClientDoesNotDumpWhenNotDebug(t *testing.T) {
	t.Setenv("TF_LOG", "")
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(io.Discard) })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"account":{"uuid":"acct-1"}}`))
	}))
	defer srv.Close()

	combined, err := (&Config{Token: "test", APIEndpoint: srv.URL}).Client()
	if err != nil {
		t.Fatal(err)
	}
	acct, _, err := combined.GodoClient().Account.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if acct.UUID != "acct-1" {
		t.Fatalf("got %#v", acct)
	}
	if strings.Contains(logs.String(), "API Response Details") {
		t.Fatalf("dumped without TF_LOG=DEBUG:\n%s", logs.String())
	}
}

// A secret's values travel in the create and update requests and in the read
// response, so none of them may reach the debug log. The keys inside a secret's
// values are chosen by the user, so the field-name redaction of the log cannot
// protect them. The key here is deliberately one that no redaction rule matches,
// so that only the entries for the secrets endpoints keep the value out of the log.
func TestClientDoesNotLogSecretValues(t *testing.T) {
	const value = "s3cret-secrets-manager-value"

	t.Setenv("TF_LOG", "DEBUG")
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(io.Discard) })

	var created, updated string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPost:
			created = string(body)
			_, _ = w.Write([]byte(`{"name":"db","region":"nyc3","version":1}`))
		case http.MethodPut:
			updated = string(body)
			_, _ = w.Write([]byte(`{"name":"db","region":"nyc3","version":2}`))
		default:
			if r.URL.Path == "/v2/security/secrets" {
				// The list endpoint is not on the allow-list and carries no values. The
				// canary sits in a field the log redaction does not mask.
				_, _ = w.Write([]byte(`{"secrets":[],"unavailable_regions":["listed-canary"]}`))
				return
			}
			_, _ = w.Write([]byte(`{"secret":"db","region":"nyc3","version":2,"values":{"connection":"` + value + `"}}`))
		}
	}))
	defer srv.Close()

	combined, err := (&Config{Token: "test", APIEndpoint: srv.URL}).Client()
	if err != nil {
		t.Fatal(err)
	}
	client := combined.GodoClient()
	ctx := context.Background()

	if _, _, err := client.Secrets.Create(ctx, &godo.SecretCreateRequest{Name: "db", Region: "nyc3", Values: map[string]string{"connection": value}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.Secrets.Update(ctx, "db", &godo.SecretUpdateRequest{Region: "nyc3", Version: 1, Values: map[string]string{"connection": value}}); err != nil {
		t.Fatal(err)
	}
	secret, _, err := client.Secrets.Get(ctx, "db", "nyc3")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(created, value) || !strings.Contains(updated, value) {
		t.Fatalf("API did not receive the value; create body: %s; update body: %s", created, updated)
	}
	if secret.Values["connection"] != value {
		t.Fatalf("the client did not return the value, got %v", secret.Values)
	}
	if strings.Contains(logs.String(), value) {
		t.Fatalf("debug log contains the secret value:\n%s", logs.String())
	}

	// Control: a request that is not on the redaction list is still dumped in
	// full. Without this, the check above would also pass if body dumping had
	// stopped working in this test.
	if _, _, err := client.Secrets.List(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "listed-canary") {
		t.Fatalf("other requests should still be dumped in full; log:\n%s", logs.String())
	}
}

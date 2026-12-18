package partnernetworkconnect

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

type fakePartnerAttachmentAPI struct {
	mu      sync.Mutex
	creates []map[string]interface{}
}

func (api *fakePartnerAttachmentAPI) start(t *testing.T) *config.CombinedConfig {
	t.Helper()
	attachment := map[string]interface{}{
		"id":                           "pa-1",
		"name":                         "tf-test",
		"state":                        "CREATED",
		"region":                       "NYC",
		"connection_bandwidth_in_mbps": 1000,
		"naas_provider":                "MEGAPORT",
		"vpc_ids":                      []string{"vpc-1"},
		"created_at":                   "2026-01-01T00:00:00Z",
		"bgp": map[string]interface{}{
			"local_router_ip": "169.254.100.1/29",
			"peer_router_asn": 133937,
			"peer_router_ip":  "169.254.100.6/29",
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/partner_network_connect/attachments", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("error decoding create request: %s", err)
		}
		api.mu.Lock()
		api.creates = append(api.creates, body)
		api.mu.Unlock()
		writePartnerAttachmentJSON(t, w, map[string]interface{}{"partner_attachment": attachment})
	})
	mux.HandleFunc("GET /v2/partner_network_connect/attachments/pa-1", func(w http.ResponseWriter, r *http.Request) {
		writePartnerAttachmentJSON(t, w, map[string]interface{}{"partner_attachment": attachment})
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	meta, err := (&config.Config{
		Token:            "test-token",
		APIEndpoint:      server.URL,
		HTTPRetryMax:     1,
		HTTPRetryWaitMin: 0.01,
		HTTPRetryWaitMax: 0.01,
	}).Client()
	if err != nil {
		t.Fatalf("error building client: %s", err)
	}
	return meta
}

func writePartnerAttachmentJSON(t *testing.T, w http.ResponseWriter, body interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Errorf("error encoding response: %s", err)
	}
}

func partnerAttachmentConfig(bgp map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"name":                         "tf-test",
		"connection_bandwidth_in_mbps": 1000,
		"region":                       "nyc",
		"naas_provider":                "MEGAPORT",
		"vpc_ids":                      []interface{}{"vpc-1"},
		"bgp":                          []interface{}{bgp},
	}
}

func partnerAttachmentRawConfig(r *schema.Resource, bgp map[string]cty.Value, authKeyWO cty.Value) cty.Value {
	ty := r.CoreConfigSchema().ImpliedType()
	attrs := map[string]cty.Value{}
	for name, attrTy := range ty.AttributeTypes() {
		attrs[name] = cty.NullVal(attrTy)
	}
	bgpTy := ty.AttributeType("bgp").ElementType()
	b := map[string]cty.Value{}
	for name, attrTy := range bgpTy.AttributeTypes() {
		b[name] = cty.NullVal(attrTy)
	}
	for name, v := range bgp {
		b[name] = v
	}
	attrs["bgp"] = cty.ListVal([]cty.Value{cty.ObjectVal(b)})
	attrs["bgp_auth_key_wo"] = authKeyWO
	return cty.ObjectVal(attrs)
}

func applyPartnerAttachment(t *testing.T, bgp map[string]interface{}, rawBGP map[string]cty.Value, authKeyWO cty.Value) (*fakePartnerAttachmentAPI, *terraform.InstanceState) {
	t.Helper()
	api := &fakePartnerAttachmentAPI{}
	meta := api.start(t)
	r := ResourceDigitalOceanPartnerAttachment()
	ctx := context.Background()

	diff, err := r.Diff(ctx, nil, terraform.NewResourceConfigRaw(partnerAttachmentConfig(bgp)), meta)
	if err != nil {
		t.Fatalf("error planning: %s", err)
	}
	diff.RawConfig = partnerAttachmentRawConfig(r, rawBGP, authKeyWO)
	state, diags := r.Apply(ctx, nil, diff, meta)
	if diags.HasError() {
		t.Fatalf("error applying: %v", diags)
	}
	if len(api.creates) != 1 {
		t.Fatalf("API received %d create requests, expected 1", len(api.creates))
	}
	return api, state
}

func TestPartnerAttachmentCreateSendsWriteOnlyBGPAuthKey(t *testing.T) {
	t.Parallel()

	api, state := applyPartnerAttachment(t,
		map[string]interface{}{"local_router_ip": "169.254.100.1/29", "peer_router_asn": 133937, "peer_router_ip": "169.254.100.6/29"},
		map[string]cty.Value{"local_router_ip": cty.StringVal("169.254.100.1/29")},
		cty.StringVal("write-only-key"),
	)

	bgp, _ := api.creates[0]["bgp"].(map[string]interface{})
	if got := bgp["auth_key"]; got != "write-only-key" {
		t.Errorf("create sent auth_key = %v, expected the write-only key", got)
	}
	for k, v := range state.Attributes {
		if strings.Contains(v, "write-only-key") {
			t.Errorf("state attribute %s holds the write-only key", k)
		}
	}
}

func TestPartnerAttachmentCreateStillSendsBGPAuthKey(t *testing.T) {
	t.Parallel()

	api, state := applyPartnerAttachment(t,
		map[string]interface{}{"local_router_ip": "169.254.100.1/29", "peer_router_asn": 133937, "peer_router_ip": "169.254.100.6/29", "auth_key": "in-state-key"},
		map[string]cty.Value{"auth_key": cty.StringVal("in-state-key")},
		cty.NullVal(cty.String),
	)

	bgp, _ := api.creates[0]["bgp"].(map[string]interface{})
	if got := bgp["auth_key"]; got != "in-state-key" {
		t.Errorf("create sent auth_key = %v, expected the configured key", got)
	}
	if got := state.Attributes["bgp.0.auth_key"]; got != "in-state-key" {
		t.Errorf("bgp.0.auth_key in state = %q, expected the configured key", got)
	}
}

func TestPartnerAttachmentBGPAuthKeyValidation(t *testing.T) {
	t.Parallel()

	writeOnly := partnerAttachmentConfig(map[string]interface{}{"local_router_ip": "169.254.100.1/29"})
	writeOnly["bgp_auth_key_wo"] = "write-only-key"
	if diags := ResourceDigitalOceanPartnerAttachment().Validate(terraform.NewResourceConfigRaw(writeOnly)); diags.HasError() {
		t.Fatalf("bgp_auth_key_wo with bgp: unexpected error: %v", diags)
	}

	both := partnerAttachmentConfig(map[string]interface{}{"auth_key": "in-state-key"})
	both["bgp_auth_key_wo"] = "write-only-key"

	withoutBGP := partnerAttachmentConfig(nil)
	delete(withoutBGP, "bgp")
	withoutBGP["bgp_auth_key_wo"] = "write-only-key"

	for name, cfg := range map[string]map[string]interface{}{
		"both keys":   both,
		"without bgp": withoutBGP,
	} {
		if !ResourceDigitalOceanPartnerAttachment().Validate(terraform.NewResourceConfigRaw(cfg)).HasError() {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestPartnerAttachmentBGPAuthKeyWriteOnlyWithoutConfig(t *testing.T) {
	t.Parallel()

	if got := bgpAuthKeyWriteOnly(cty.NilVal); got != "" {
		t.Errorf("key = %q, expected none without a configuration", got)
	}
}

package uptime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/util"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const testSlackURL = "https://hooks.slack.com/services/T000/B000/secret"

// fakeUptimeAlertAPI echoes the submitted alert back, webhook URL included, as
// the uptime API does.
type fakeUptimeAlertAPI struct {
	mu       sync.Mutex
	requests []map[string]interface{}
	alert    map[string]interface{}
}

func (api *fakeUptimeAlertAPI) start(t *testing.T) *config.CombinedConfig {
	t.Helper()
	save := func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("error decoding request: %s", err)
		}
		body["id"] = "alert-1"
		api.mu.Lock()
		api.requests = append(api.requests, body)
		api.alert = body
		api.mu.Unlock()
		writeJSON(t, w, map[string]interface{}{"alert": body})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/uptime/checks/check-1/alerts", save)
	mux.HandleFunc("PUT /v2/uptime/checks/check-1/alerts/alert-1", save)
	mux.HandleFunc("GET /v2/uptime/checks/check-1/alerts/alert-1", func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		alert := api.alert
		api.mu.Unlock()
		writeJSON(t, w, map[string]interface{}{"alert": alert})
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

func writeJSON(t *testing.T, w http.ResponseWriter, body interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Errorf("error encoding response: %s", err)
	}
}

func uptimeAlertConfig(slack map[string]interface{}) map[string]interface{} {
	slack["channel"] = "alerts"
	return map[string]interface{}{
		"name":          "down",
		"check_id":      "check-1",
		"type":          "down",
		"period":        "2m",
		"notifications": []interface{}{map[string]interface{}{"slack": []interface{}{slack}}},
	}
}

// rawUptimeAlertConfig builds the raw configuration, which is the only place
// write-only values reach the provider.
func rawUptimeAlertConfig(t *testing.T, cfg map[string]interface{}, urlWO string) cty.Value {
	t.Helper()
	ty := ResourceDigitalOceanUptimeAlert().CoreConfigSchema().ImpliedType()
	slackTy := ty.AttributeType("notifications").ElementType().AttributeType("slack").ElementType()
	slack := cfg["notifications"].([]interface{})[0].(map[string]interface{})["slack"].([]interface{})[0].(map[string]interface{})

	slackAttrs := map[string]cty.Value{}
	for name, attrTy := range slackTy.AttributeTypes() {
		slackAttrs[name] = cty.NullVal(attrTy)
	}
	slackAttrs["channel"] = cty.StringVal(slack["channel"].(string))
	if v, ok := slack["url"]; ok {
		slackAttrs["url"] = cty.StringVal(v.(string))
	}
	if v, ok := slack["url_wo_version"]; ok {
		slackAttrs["url_wo_version"] = cty.NumberIntVal(int64(v.(int)))
	}
	if urlWO != "" {
		slackAttrs["url_wo"] = cty.StringVal(urlWO)
	}

	attrs := map[string]cty.Value{}
	for name, attrTy := range ty.AttributeTypes() {
		attrs[name] = cty.NullVal(attrTy)
	}
	attrs["notifications"] = cty.ListVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{
		"slack": cty.ListVal([]cty.Value{cty.ObjectVal(slackAttrs)}),
		"email": cty.NullVal(cty.List(cty.String)),
	})})
	return cty.ObjectVal(attrs)
}

func applyUptimeAlert(t *testing.T, api *fakeUptimeAlertAPI, state *terraform.InstanceState, cfg map[string]interface{}, urlWO string) *terraform.InstanceState {
	t.Helper()
	meta := api.start(t)
	r := ResourceDigitalOceanUptimeAlert()
	ctx := context.Background()

	diff, err := r.Diff(ctx, state, terraform.NewResourceConfigRaw(cfg), meta)
	if err != nil {
		t.Fatalf("error planning: %s", err)
	}
	diff.RawConfig = rawUptimeAlertConfig(t, cfg, urlWO)
	newState, diags := r.Apply(ctx, state, diff, meta)
	if diags.HasError() {
		t.Fatalf("error applying: %v", diags)
	}
	return newState
}

func sentSlackURL(body map[string]interface{}) interface{} {
	notifications := body["notifications"].(map[string]interface{})
	return notifications["slack"].([]interface{})[0].(map[string]interface{})["url"]
}

func TestUptimeAlertWriteOnlySlackURL(t *testing.T) {
	api := &fakeUptimeAlertAPI{}

	state := applyUptimeAlert(t, api, nil, uptimeAlertConfig(map[string]interface{}{"url_wo_version": 1}), testSlackURL)

	if got := sentSlackURL(api.requests[0]); got != testSlackURL {
		t.Errorf("create sent url = %v, expected the write-only value", got)
	}
	for k, v := range state.Attributes {
		if strings.Contains(v, testSlackURL) {
			t.Errorf("state attribute %s holds the webhook URL", k)
		}
	}
	if got := state.Attributes["notifications.0.slack.0.url_wo_version"]; got != "1" {
		t.Errorf("url_wo_version = %q, expected 1", got)
	}

	state = applyUptimeAlert(t, api, state, uptimeAlertConfig(map[string]interface{}{"url_wo_version": 2}), testSlackURL+"-rotated")

	if len(api.requests) != 2 {
		t.Fatalf("sent %d requests, expected an update after the version change", len(api.requests))
	}
	if got := sentSlackURL(api.requests[1]); got != testSlackURL+"-rotated" {
		t.Errorf("update sent url = %v, expected the new write-only value", got)
	}
	for k, v := range state.Attributes {
		if strings.Contains(v, testSlackURL) {
			t.Errorf("state attribute %s holds the webhook URL after update", k)
		}
	}
}

func TestUptimeAlertPlainSlackURLStillStored(t *testing.T) {
	api := &fakeUptimeAlertAPI{}

	state := applyUptimeAlert(t, api, nil, uptimeAlertConfig(map[string]interface{}{"url": testSlackURL}), "")

	if got := sentSlackURL(api.requests[0]); got != testSlackURL {
		t.Errorf("create sent url = %v, expected the configured value", got)
	}
	if got := state.Attributes["notifications.0.slack.0.url"]; got != testSlackURL {
		t.Errorf("url = %q, expected it stored as before", got)
	}
}

func TestUptimeAlertEmptyWriteOnlySlackURLRejected(t *testing.T) {
	cfg := uptimeAlertConfig(map[string]interface{}{"url_wo": "", "url_wo_version": 1})
	diags := ResourceDigitalOceanUptimeAlert().Validate(terraform.NewResourceConfigRaw(cfg))
	if !diags.HasError() {
		t.Fatal("expected an empty url_wo to be rejected, like an empty url")
	}
}

func TestUptimeAlertSlackURLValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		slack   map[string]interface{}
		urlWO   string
		wantErr string
	}{
		"plain url":             {slack: map[string]interface{}{"url": testSlackURL}},
		"write-only url":        {slack: map[string]interface{}{"url_wo_version": 1}, urlWO: testSlackURL},
		"no url":                {slack: map[string]interface{}{}, wantErr: "notifications.0.slack.0: one of url or url_wo is required"},
		"both urls":             {slack: map[string]interface{}{"url": testSlackURL, "url_wo_version": 1}, urlWO: testSlackURL, wantErr: "only one of url or url_wo"},
		"write-only no version": {slack: map[string]interface{}{}, urlWO: testSlackURL, wantErr: "url_wo_version is required"},
	} {
		t.Run(name, func(t *testing.T) {
			err := util.ValidateWriteOnlyFields(rawUptimeAlertConfig(t, uptimeAlertConfig(tc.slack), tc.urlWO), uptimeAlertWriteOnlyFields)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error = %v, expected %q", err, tc.wantErr)
			}
		})
	}
}

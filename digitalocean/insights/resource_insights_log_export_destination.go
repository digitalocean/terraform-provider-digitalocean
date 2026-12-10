package insights

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func ResourceDigitalOceanInsightsLogExportDestination() *schema.Resource {
	headerSchema := insightsLogExportHeaderSchema()

	return &schema.Resource{
		CreateContext: resourceDigitalOceanInsightsLogExportDestinationCreate,
		ReadContext:   resourceDigitalOceanInsightsLogExportDestinationRead,
		UpdateContext: resourceDigitalOceanInsightsLogExportDestinationUpdate,
		DeleteContext: resourceDigitalOceanInsightsLogExportDestinationDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"uuid": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The UUID of the log export destination.",
			},
			"name": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.StringIsNotEmpty,
				Description:  "The destination's display name. Must be unique within the team.",
			},
			"endpoint": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validateInsightsLogExportHTTPSEndpoint,
				Description:  "The HTTPS OTLP/HTTP base URL. Do not include /v1/logs or credentials; use headers for credentials.",
			},
			"enabled": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Whether logs are sent to this destination.",
			},
			"header": {
				Type:        schema.TypeSet,
				Optional:    true,
				MaxItems:    20,
				Description: "Headers sent with each export request. Secret values are never returned by the API.",
				Elem:        headerSchema,
				Set:         schema.HashResource(headerSchema),
			},
			"status": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "Delivery status of the destination across regions.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"delivery_status": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"region": {
							Type:     schema.TypeList,
							Computed: true,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"region": {
										Type:     schema.TypeString,
										Computed: true,
									},
									"delivery_status": {
										Type:     schema.TypeString,
										Computed: true,
									},
									"error_code": {
										Type:     schema.TypeString,
										Computed: true,
									},
									"error_http_status": {
										Type:     schema.TypeInt,
										Computed: true,
									},
									"error_message": {
										Type:     schema.TypeString,
										Computed: true,
									},
								},
							},
						},
					},
				},
			},
			"created_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The time the destination was created.",
			},
			"updated_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The time the destination was last updated.",
			},
		},
	}
}

func insightsLogExportHeaderSchema() *schema.Resource {
	return &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.StringIsNotEmpty,
				Description:  "The header name, such as Authorization or X-Scope-OrgID.",
			},
			"value": {
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
				Description: "The header value. Required on create for secret headers. On update, omit or leave empty for an existing secret to keep the stored credential.",
			},
			"secret": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "When true, the value is a credential and is never returned by the API.",
			},
			"secret_configured": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "True when secret is true and a value is stored for the header.",
			},
		},
	}
}

func resourceDigitalOceanInsightsLogExportDestinationCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	headers, err := expandInsightsLogExportHeaders(d.Get("header"), false)
	if err != nil {
		return diag.FromErr(err)
	}

	createRequest := &godo.InsightsLogExportDestinationCreateRequest{
		Name:     d.Get("name").(string),
		Endpoint: d.Get("endpoint").(string),
		Headers:  headers,
		Enabled:  godo.PtrTo(d.Get("enabled").(bool)),
	}

	log.Printf("[DEBUG] Creating Insights log export destination name=%q endpoint=%q headers=%d",
		createRequest.Name, createRequest.Endpoint, len(createRequest.Headers))
	destination, _, err := client.Insights.CreateLogExportDestination(ctx, createRequest)
	if err != nil {
		return diag.Errorf("Error creating Insights log export destination: %s", err)
	}

	d.SetId(destination.UUID)
	log.Printf("[INFO] Insights log export destination created, ID: %s", d.Id())

	return resourceDigitalOceanInsightsLogExportDestinationRead(ctx, d, meta)
}

func resourceDigitalOceanInsightsLogExportDestinationRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	destination, resp, err := client.Insights.GetLogExportDestination(ctx, d.Id())
	if err != nil {
		if resp != nil && resp.StatusCode == 404 {
			log.Printf("[DEBUG] Insights log export destination (%s) was not found - removing from state", d.Id())
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error retrieving Insights log export destination: %s", err)
	}

	d.Set("uuid", destination.UUID)
	d.Set("name", destination.Name)
	d.Set("endpoint", destination.Endpoint)
	d.Set("enabled", destination.Enabled)
	d.Set("created_at", destination.CreatedAt.Format(time.RFC3339))
	d.Set("updated_at", destination.UpdatedAt.Format(time.RFC3339))

	if err := d.Set("header", flattenInsightsLogExportHeaders(d, destination.Headers)); err != nil {
		return diag.Errorf("Error setting Insights log export destination headers: %s", err)
	}
	if err := d.Set("status", flattenInsightsLogExportDestinationStatus(destination.Status)); err != nil {
		return diag.Errorf("Error setting Insights log export destination status: %s", err)
	}

	return nil
}

func resourceDigitalOceanInsightsLogExportDestinationUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	current, resp, err := client.Insights.GetLogExportDestination(ctx, d.Id())
	if err != nil {
		if resp != nil && resp.StatusCode == 404 {
			d.SetId("")
			return diag.Errorf("Insights log export destination (%s) was not found during update", d.Id())
		}
		return diag.Errorf("Error retrieving Insights log export destination for update: %s", err)
	}

	// Headers always replaces the stored list. Start from WritableHeaders so
	// existing secrets keep an empty value, then overlay Terraform config.
	// Never leave Headers nil — that wipes every header including secrets.
	headers, err := expandInsightsLogExportHeadersForUpdate(d, current)
	if err != nil {
		return diag.FromErr(err)
	}

	updateRequest := &godo.InsightsLogExportDestinationUpdateRequest{
		Name:     godo.PtrTo(d.Get("name").(string)),
		Endpoint: godo.PtrTo(d.Get("endpoint").(string)),
		Enabled:  godo.PtrTo(d.Get("enabled").(bool)),
		Headers:  headers,
	}

	log.Printf("[DEBUG] Updating Insights log export destination id=%s headers=%d", d.Id(), len(headers))
	_, _, err = client.Insights.UpdateLogExportDestination(ctx, d.Id(), updateRequest)
	if err != nil {
		return diag.Errorf("Error updating Insights log export destination: %s", err)
	}

	return resourceDigitalOceanInsightsLogExportDestinationRead(ctx, d, meta)
}

func resourceDigitalOceanInsightsLogExportDestinationDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	log.Printf("[INFO] Deleting Insights log export destination: %s", d.Id())
	resp, err := client.Insights.DeleteLogExportDestination(ctx, d.Id())
	if err != nil {
		if resp != nil && resp.StatusCode == 404 {
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error deleting Insights log export destination: %s", err)
	}

	d.SetId("")
	return nil
}

func expandInsightsLogExportHeaders(raw interface{}, update bool) ([]godo.InsightsLogExportHeader, error) {
	if raw == nil {
		return []godo.InsightsLogExportHeader{}, nil
	}

	set, ok := raw.(*schema.Set)
	if !ok {
		return nil, fmt.Errorf("headers must be a set")
	}

	items := set.List()
	out := make([]godo.InsightsLogExportHeader, 0, len(items))
	seen := map[string]struct{}{}

	for _, item := range items {
		m := item.(map[string]interface{})
		name := strings.TrimSpace(m["name"].(string))
		if name == "" {
			return nil, fmt.Errorf("header name cannot be empty")
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("duplicate header name %q", name)
		}
		seen[key] = struct{}{}

		secret := m["secret"].(bool)
		value := ""
		if v, ok := m["value"].(string); ok {
			value = v
		}
		if secret && value == "" && !update {
			return nil, fmt.Errorf("secret header %q requires a value on create", name)
		}

		out = append(out, godo.InsightsLogExportHeader{
			Name:   name,
			Value:  value,
			Secret: secret,
		})
	}

	return out, nil
}

// expandInsightsLogExportHeadersForUpdate builds the Headers payload for an
// update. It starts from WritableHeaders (empty secret values = keep), then
// overlays Terraform config. The Terraform header set is the full desired
// list. Existing secrets keep an empty value unless the configured value
// changed; new secret names require a non-empty value.
func expandInsightsLogExportHeadersForUpdate(d *schema.ResourceData, current *godo.InsightsLogExportDestination) ([]godo.InsightsLogExportHeader, error) {
	raw := d.Get("header")
	set, ok := raw.(*schema.Set)
	if !ok || set == nil {
		// Explicit empty list clears headers; never return nil.
		return []godo.InsightsLogExportHeader{}, nil
	}

	tfHeaders := make([]godo.InsightsLogExportHeader, 0, set.Len())
	for _, item := range set.List() {
		m := item.(map[string]interface{})
		name := strings.TrimSpace(m["name"].(string))
		value := ""
		if v, ok := m["value"].(string); ok {
			value = v
		}
		secret := false
		if v, ok := m["secret"].(bool); ok {
			secret = v
		}
		tfHeaders = append(tfHeaders, godo.InsightsLogExportHeader{
			Name:   name,
			Value:  value,
			Secret: secret,
		})
	}

	return mergeInsightsLogExportHeadersForUpdate(tfHeaders, current.WritableHeaders(), changedSecretHeaderValues(d))
}

// mergeInsightsLogExportHeadersForUpdate overlays Terraform headers onto
// WritableHeaders. Existing secrets keep an empty value unless listed in
// changedSecrets; new secret names require a non-empty value. The returned
// slice is never nil.
func mergeInsightsLogExportHeadersForUpdate(tfHeaders, writable []godo.InsightsLogExportHeader, changedSecrets map[string]string) ([]godo.InsightsLogExportHeader, error) {
	writableByName := map[string]godo.InsightsLogExportHeader{}
	for _, h := range writable {
		writableByName[strings.ToLower(h.Name)] = h
	}

	out := make([]godo.InsightsLogExportHeader, 0, len(tfHeaders))
	seen := map[string]struct{}{}

	for _, tf := range tfHeaders {
		name := strings.TrimSpace(tf.Name)
		if name == "" {
			return nil, fmt.Errorf("header name cannot be empty")
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("duplicate header name %q", name)
		}
		seen[key] = struct{}{}

		// Start from WritableHeaders when the name already exists.
		h := godo.InsightsLogExportHeader{Name: name, Secret: tf.Secret}
		if base, ok := writableByName[key]; ok {
			h = base
			h.Name = name
			h.Secret = tf.Secret
		}

		if tf.Secret {
			if base, ok := writableByName[key]; ok && base.Secret {
				// Existing secret: empty value keeps the stored credential.
				h.Value = ""
				if newVal, changed := changedSecrets[key]; changed {
					h.Value = newVal
				}
			} else {
				if tf.Value == "" {
					return nil, fmt.Errorf("secret header %q requires a value when newly added", name)
				}
				h.Value = tf.Value
			}
		} else {
			h.Value = tf.Value
		}

		out = append(out, h)
	}

	return out, nil
}

func changedSecretHeaderValues(d *schema.ResourceData) map[string]string {
	changed := map[string]string{}
	if !d.HasChange("header") {
		return changed
	}

	oldRaw, newRaw := d.GetChange("header")
	oldMap := insightsHeaderValueMap(oldRaw)
	newMap := insightsHeaderValueMap(newRaw)

	for key, nh := range newMap {
		if !nh.secret {
			continue
		}
		oh, ok := oldMap[key]
		if !ok || !oh.secret || oh.value != nh.value {
			changed[key] = nh.value
		}
	}
	return changed
}

type insightsHeaderValue struct {
	value  string
	secret bool
}

func insightsHeaderValueMap(raw interface{}) map[string]insightsHeaderValue {
	out := map[string]insightsHeaderValue{}
	set, ok := raw.(*schema.Set)
	if !ok || set == nil {
		return out
	}
	for _, item := range set.List() {
		m := item.(map[string]interface{})
		name := strings.ToLower(strings.TrimSpace(m["name"].(string)))
		value := ""
		if v, ok := m["value"].(string); ok {
			value = v
		}
		secret := false
		if v, ok := m["secret"].(bool); ok {
			secret = v
		}
		out[name] = insightsHeaderValue{value: value, secret: secret}
	}
	return out
}

func flattenInsightsLogExportHeaders(d *schema.ResourceData, headers []godo.InsightsLogExportDestinationHeader) *schema.Set {
	headerSchema := insightsLogExportHeaderSchema()
	set := schema.NewSet(schema.HashResource(headerSchema), []interface{}{})

	// Preserve secret values from state so Terraform does not plan a perpetual diff.
	stateValues := map[string]string{}
	if raw, ok := d.GetOk("header"); ok {
		if existing, ok := raw.(*schema.Set); ok {
			for _, item := range existing.List() {
				m := item.(map[string]interface{})
				name := strings.ToLower(m["name"].(string))
				if v, ok := m["value"].(string); ok {
					stateValues[name] = v
				}
			}
		}
	}

	for _, h := range headers {
		item := map[string]interface{}{
			"name":              h.Name,
			"secret":            h.Secret,
			"secret_configured": h.SecretConfigured,
			"value":             h.Value,
		}
		if h.Secret {
			// Only preserve state when the API still has a secret configured.
			// Clearing value when secret_configured is false surfaces drift so
			// the next apply can restore the credential from config.
			if h.SecretConfigured {
				if v, ok := stateValues[strings.ToLower(h.Name)]; ok {
					item["value"] = v
				} else {
					item["value"] = ""
				}
			} else {
				item["value"] = ""
			}
		}
		set.Add(item)
	}

	return set
}

func flattenInsightsLogExportDestinationStatus(status *godo.InsightsLogExportDestinationStatus) []interface{} {
	if status == nil {
		return []interface{}{}
	}

	regions := make([]interface{}, 0, len(status.Regions))
	for _, r := range status.Regions {
		region := map[string]interface{}{
			"region":          r.Region,
			"delivery_status": r.DeliveryStatus,
		}
		// Omit last_success_at / last_report_at: they change on refresh and
		// would show perpetual "changed outside of Terraform" plan noise.
		if r.Error != nil {
			region["error_code"] = r.Error.Code
			region["error_http_status"] = r.Error.HTTPStatus
			region["error_message"] = r.Error.Message
		}
		regions = append(regions, region)
	}

	return []interface{}{
		map[string]interface{}{
			"delivery_status": status.DeliveryStatus,
			"region":          regions,
		},
	}
}

func validateInsightsLogExportHTTPSEndpoint(val interface{}, key string) (warns []string, errs []error) {
	v, ok := val.(string)
	if !ok {
		errs = append(errs, fmt.Errorf("%q must be a string", key))
		return
	}
	raw := strings.TrimSpace(v)
	if raw == "" {
		errs = append(errs, fmt.Errorf("%q cannot be empty", key))
		return
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		errs = append(errs, fmt.Errorf("%q must be a valid URL: %s", key, err))
		return
	}
	if u.Scheme != "https" {
		errs = append(errs, fmt.Errorf("%q must use HTTPS scheme", key))
	}
	if u.Host == "" {
		errs = append(errs, fmt.Errorf("%q must include a host", key))
	}
	if u.User != nil {
		errs = append(errs, fmt.Errorf("%q must not include credentials; use headers instead", key))
	}
	path := strings.TrimSuffix(u.EscapedPath(), "/")
	if strings.HasSuffix(strings.ToLower(path), "/v1/logs") {
		errs = append(errs, fmt.Errorf("%q must not include the /v1/logs path suffix", key))
	}
	return
}

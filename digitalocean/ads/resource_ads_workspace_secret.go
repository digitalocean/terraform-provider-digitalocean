package ads

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// ResourceDigitalOceanADSWorkspaceSecret returns the
// digitalocean_ads_workspace_secret resource. The API never returns secret
// values, so Read only observes the property key names and version.
func ResourceDigitalOceanADSWorkspaceSecret() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceDigitalOceanADSWorkspaceSecretPut,
		ReadContext:   resourceDigitalOceanADSWorkspaceSecretRead,
		UpdateContext: resourceDigitalOceanADSWorkspaceSecretPut,
		DeleteContext: resourceDigitalOceanADSWorkspaceSecretDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceDigitalOceanADSWorkspaceSecretImport,
		},
		Schema: map[string]*schema.Schema{
			"region": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "DigitalOcean region slug of the workspace",
				ValidateFunc: validation.NoZeroValues,
			},
			"workspace_id": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "UUID of the workspace that holds the secret",
				ValidateFunc: validation.NoZeroValues,
			},
			"key": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "Name of the secret, as data flows reference it",
				ValidateFunc: validation.NoZeroValues,
			},
			"data": {
				Type:         schema.TypeMap,
				Optional:     true,
				Sensitive:    true,
				Elem:         &schema.Schema{Type: schema.TypeString},
				ExactlyOneOf: []string{"data", "data_wo"},
				Description:  "Secret properties as a map of strings. Stored in state; use `data_wo` to avoid that.",
			},
			"data_wo": {
				Type:         schema.TypeString,
				Optional:     true,
				Sensitive:    true,
				WriteOnly:    true,
				ExactlyOneOf: []string{"data", "data_wo"},
				RequiredWith: []string{"data_wo_version"},
				Description:  "Secret properties as a JSON object of strings. Write-only; requires Terraform 1.11 or later.",
			},
			"data_wo_version": {
				Type:         schema.TypeInt,
				Optional:     true,
				RequiredWith: []string{"data_wo"},
				Description:  "Version of `data_wo`. Change this value to put new secret data.",
			},
			"keys": {
				Type:        schema.TypeList,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "Property names stored in the secret",
			},
			"version": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Current version of the secret",
			},
			"created_time": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "When the current version was written",
			},
		},
	}
}

func workspaceSecretID(region, workspace, key string) string {
	return strings.Join([]string{region, workspace, key}, ",")
}

// workspaceSecretData returns the properties to put, from `data` or from the
// raw config for `data_wo`. Errors never include values.
func workspaceSecretData(d *schema.ResourceData) (map[string]string, error) {
	// GetOk reports data = {} as unset, so also check the config.
	raw, diags := d.GetRawConfigAt(cty.GetAttrPath("data"))
	dataConfigured := !diags.HasError() && raw.IsKnown() && !raw.IsNull()
	if _, ok := d.GetOk("data"); ok || dataConfigured {
		v := d.Get("data").(map[string]interface{})
		if len(v) == 0 {
			return nil, fmt.Errorf("data must contain at least one property")
		}
		out := make(map[string]string, len(v))
		for k, val := range v {
			out[k] = val.(string)
		}
		return out, nil
	}

	wo, diags := d.GetRawConfigAt(cty.GetAttrPath("data_wo"))
	if diags.HasError() || wo.IsNull() || !wo.IsKnown() {
		return nil, fmt.Errorf("one of data or data_wo must be set")
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(wo.AsString()), &out); err != nil || len(out) == 0 {
		return nil, fmt.Errorf("data_wo must be a non-empty JSON object of string values")
	}
	return out, nil
}

func resourceDigitalOceanADSWorkspaceSecretPut(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()
	region := d.Get("region").(string)
	workspace := d.Get("workspace_id").(string)
	key := d.Get("key").(string)

	data, err := workspaceSecretData(d)
	if err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[DEBUG] ADS workspace secret put: key=%q workspace=%q region=%q", key, workspace, region)
	_, _, err = client.ADS.PutWorkspaceSecret(ctx, &godo.ADSPutWorkspaceSecretRequest{
		Region:    region,
		UUID:      workspace,
		SecretKey: key,
		Data:      data,
	})
	if err != nil {
		return diag.Errorf("Error putting ADS workspace secret %s in workspace %s (%s): %s", key, workspace, region, err)
	}
	d.SetId(workspaceSecretID(region, workspace, key))

	return resourceDigitalOceanADSWorkspaceSecretRead(ctx, d, meta)
}

func resourceDigitalOceanADSWorkspaceSecretRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()
	region := d.Get("region").(string)
	workspace := d.Get("workspace_id").(string)
	key := d.Get("key").(string)

	out, resp, err := client.ADS.GetWorkspaceSecret(ctx, region, workspace, key)
	if err != nil {
		if isNotFound(resp) {
			log.Printf("[WARN] ADS workspace secret (%s) not found - removing from state", d.Id())
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error retrieving ADS workspace secret (%s): %s", d.Id(), err)
	}

	var keys []string
	version := 0
	created := ""
	if out.Data != nil {
		keys = append(keys, out.Data.Keys...)
		if out.Data.Metadata != nil {
			version = int(out.Data.Metadata.Version)
			created = out.Data.Metadata.CreatedTime
		}
	}
	sort.Strings(keys)

	if err := d.Set("keys", keys); err != nil {
		return diag.Errorf("error setting keys: %s", err)
	}
	if err := d.Set("version", version); err != nil {
		return diag.Errorf("error setting version: %s", err)
	}
	if err := d.Set("created_time", created); err != nil {
		return diag.Errorf("error setting created_time: %s", err)
	}

	// Values are never returned, so drift is only visible in key names. When
	// they no longer match `data`, drop it so the next plan puts it again.
	if stored, ok := d.Get("data").(map[string]interface{}); ok && len(stored) > 0 && !sameKeys(stored, keys) {
		log.Printf("[WARN] ADS workspace secret (%s) property names changed outside Terraform", d.Id())
		if err := d.Set("data", nil); err != nil {
			return diag.Errorf("error setting data: %s", err)
		}
	}
	return nil
}

func sameKeys(stored map[string]interface{}, keys []string) bool {
	if len(stored) != len(keys) {
		return false
	}
	for _, k := range keys {
		if _, ok := stored[k]; !ok {
			return false
		}
	}
	return true
}

func resourceDigitalOceanADSWorkspaceSecretDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()
	region := d.Get("region").(string)
	workspace := d.Get("workspace_id").(string)
	key := d.Get("key").(string)

	resp, err := client.ADS.DeleteWorkspaceSecret(ctx, region, workspace, key)
	if err != nil && !isNotFound(resp) {
		return diag.Errorf("Error deleting ADS workspace secret (%s): %s", d.Id(), err)
	}
	return nil
}

// resourceDigitalOceanADSWorkspaceSecretImport accepts
// "region,workspace_id,key". Import leaves `data` empty because the API
// never returns values; the next apply puts the configured data.
func resourceDigitalOceanADSWorkspaceSecretImport(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	parts := strings.Split(d.Id(), ",")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return nil, fmt.Errorf("import ID must be in the form 'region,workspace_id,key', got %q", d.Id())
	}
	for k, v := range map[string]string{"region": parts[0], "workspace_id": parts[1], "key": parts[2]} {
		if err := d.Set(k, v); err != nil {
			return nil, err
		}
	}
	return []*schema.ResourceData{d}, nil
}

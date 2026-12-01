package insights

import (
	"context"
	"log"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func ResourceDigitalOceanInsightsLogExportPolicy() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceDigitalOceanInsightsLogExportPolicyCreate,
		ReadContext:   resourceDigitalOceanInsightsLogExportPolicyRead,
		UpdateContext: resourceDigitalOceanInsightsLogExportPolicyUpdate,
		DeleteContext: resourceDigitalOceanInsightsLogExportPolicyDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"uuid": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The UUID of the log export policy.",
			},
			"name": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.StringIsNotEmpty,
				Description:  "The policy's display name. Must be unique within the team.",
			},
			"destination_uuid": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.IsUUID,
				Description:  "The UUID of the log export destination that receives the logs.",
			},
			"region": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringIsNotEmpty,
				Description:  "The region whose logs are exported. Changing this forces a new policy.",
			},
			"enabled": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Whether logs are exported by this policy.",
			},
			"resource_urns": {
				Type:        schema.TypeSet,
				Optional:    true,
				MaxItems:    100,
				Description: "Resource URNs whose logs are exported (for example do:droplet:12345). Empty selects all logs of the team in the region.",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"created_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The time the policy was created.",
			},
			"updated_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The time the policy was last updated.",
			},
		},
	}
}

func resourceDigitalOceanInsightsLogExportPolicyCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	createRequest := &godo.InsightsLogExportPolicyCreateRequest{
		Name:            d.Get("name").(string),
		DestinationUUID: d.Get("destination_uuid").(string),
		Region:          d.Get("region").(string),
		ResourceURNs:    expandInsightsLogExportResourceURNs(d.Get("resource_urns")),
		Enabled:         godo.PtrTo(d.Get("enabled").(bool)),
	}

	log.Printf("[DEBUG] Creating Insights log export policy name=%q destination=%q region=%q",
		createRequest.Name, createRequest.DestinationUUID, createRequest.Region)
	policy, _, err := client.Insights.CreateLogExportPolicy(ctx, createRequest)
	if err != nil {
		return diag.Errorf("Error creating Insights log export policy: %s", err)
	}

	d.SetId(policy.UUID)
	log.Printf("[INFO] Insights log export policy created, ID: %s", d.Id())

	return resourceDigitalOceanInsightsLogExportPolicyRead(ctx, d, meta)
}

func resourceDigitalOceanInsightsLogExportPolicyRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	policy, resp, err := client.Insights.GetLogExportPolicy(ctx, d.Id())
	if err != nil {
		if resp != nil && resp.StatusCode == 404 {
			log.Printf("[DEBUG] Insights log export policy (%s) was not found - removing from state", d.Id())
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error retrieving Insights log export policy: %s", err)
	}

	d.Set("uuid", policy.UUID)
	d.Set("name", policy.Name)
	d.Set("destination_uuid", policy.DestinationUUID)
	d.Set("region", policy.Region)
	d.Set("enabled", policy.Enabled)
	d.Set("created_at", policy.CreatedAt.Format(time.RFC3339))
	d.Set("updated_at", policy.UpdatedAt.Format(time.RFC3339))

	if err := d.Set("resource_urns", flattenInsightsLogExportResourceURNs(policy.ResourceURNs)); err != nil {
		return diag.Errorf("Error setting Insights log export policy resource_urns: %s", err)
	}

	return nil
}

func resourceDigitalOceanInsightsLogExportPolicyUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	// ResourceURNs always replaces the stored list and must always be sent.
	// A nil or empty list clears it and selects all logs in the region.
	updateRequest := &godo.InsightsLogExportPolicyUpdateRequest{
		Name:            godo.PtrTo(d.Get("name").(string)),
		DestinationUUID: godo.PtrTo(d.Get("destination_uuid").(string)),
		Enabled:         godo.PtrTo(d.Get("enabled").(bool)),
		ResourceURNs:    expandInsightsLogExportResourceURNs(d.Get("resource_urns")),
	}

	log.Printf("[DEBUG] Updating Insights log export policy id=%s resource_urns=%d",
		d.Id(), len(updateRequest.ResourceURNs))
	_, _, err := client.Insights.UpdateLogExportPolicy(ctx, d.Id(), updateRequest)
	if err != nil {
		return diag.Errorf("Error updating Insights log export policy: %s", err)
	}

	return resourceDigitalOceanInsightsLogExportPolicyRead(ctx, d, meta)
}

func resourceDigitalOceanInsightsLogExportPolicyDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	log.Printf("[INFO] Deleting Insights log export policy: %s", d.Id())
	resp, err := client.Insights.DeleteLogExportPolicy(ctx, d.Id())
	if err != nil {
		if resp != nil && resp.StatusCode == 404 {
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error deleting Insights log export policy: %s", err)
	}

	d.SetId("")
	return nil
}

func expandInsightsLogExportResourceURNs(raw interface{}) []string {
	if raw == nil {
		return []string{}
	}
	set, ok := raw.(*schema.Set)
	if !ok || set == nil {
		return []string{}
	}
	items := set.List()
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func flattenInsightsLogExportResourceURNs(urns []string) *schema.Set {
	out := schema.NewSet(schema.HashString, []interface{}{})
	for _, urn := range urns {
		if urn != "" {
			out.Add(urn)
		}
	}
	return out
}

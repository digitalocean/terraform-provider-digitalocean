package monitoring

import (
	"context"
	"log"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/tag"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/util"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var monitorAlertWriteOnlyFields = []util.WriteOnlyField{
	{Block: []string{"alerts", "0", "slack", "*"}, Attr: "url", Required: true},
}

func ResourceDigitalOceanMonitorAlert() *schema.Resource {
	r := resourceDigitalOceanMonitorAlert()
	slack := r.Schema["alerts"].Elem.(*schema.Resource).Schema["slack"].Elem.(*schema.Resource).Schema
	util.AddWriteOnlyAttr(slack, "url", "The webhook URL for Slack")
	return r
}

func resourceDigitalOceanMonitorAlert() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceDigitalOceanMonitorAlertCreate,
		ReadContext:   resourceDigitalOceanMonitorAlertRead,
		UpdateContext: resourceDigitalOceanMonitorAlertUpdate,
		DeleteContext: resourceDigitalOceanMonitorAlertDelete,
		CustomizeDiff: func(ctx context.Context, d *schema.ResourceDiff, meta interface{}) error {
			return util.ValidateWriteOnlyFields(d.GetRawConfig(), monitorAlertWriteOnlyFields)
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"uuid": {
				Type:     schema.TypeString,
				Computed: true,
			},

			"type": {
				Type:     schema.TypeString,
				Required: true,
				ValidateFunc: validation.StringInSlice([]string{
					godo.DropletCPUUtilizationPercent,
					godo.DropletMemoryUtilizationPercent,
					godo.DropletDiskUtilizationPercent,
					godo.DropletPublicOutboundBandwidthRate,
					godo.DropletPublicInboundBandwidthRate,
					godo.DropletPrivateOutboundBandwidthRate,
					godo.DropletPrivateInboundBandwidthRate,
					godo.DropletDiskReadRate,
					godo.DropletDiskWriteRate,
					godo.DropletOneMinuteLoadAverage,
					godo.DropletFiveMinuteLoadAverage,
					godo.DropletFifteenMinuteLoadAverage,
					godo.LoadBalancerCPUUtilizationPercent,
					godo.LoadBalancerConnectionUtilizationPercent,
					godo.LoadBalancerDropletHealth,
					godo.LoadBalancerTLSUtilizationPercent,
					godo.LoadBalancerIncreaseInHTTPErrorRatePercentage4xx,
					godo.LoadBalancerIncreaseInHTTPErrorRatePercentage5xx,
					godo.LoadBalancerIncreaseInHTTPErrorRateCount4xx,
					godo.LoadBalancerIncreaseInHTTPErrorRateCount5xx,
					godo.LoadBalancerHighHttpResponseTime,
					godo.LoadBalancerHighHttpResponseTime50P,
					godo.LoadBalancerHighHttpResponseTime95P,
					godo.LoadBalancerHighHttpResponseTime99P,
					godo.DbaasFifteenMinuteLoadAverage,
					godo.DbaasMemoryUtilizationPercent,
					godo.DbaasDiskUtilizationPercent,
					godo.DbaasCPUUtilizationPercent,
				}, false),
			},

			"compare": {
				Type:     schema.TypeString,
				Required: true,
				ValidateFunc: validation.StringInSlice([]string{
					string(godo.GreaterThan),
					string(godo.LessThan),
				}, false),
				Description: "The comparison operator to use for value",
			},

			"description": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Description of the alert policy",
			},

			"enabled": {
				Type:     schema.TypeBool,
				Default:  true,
				Optional: true,
			},

			"value": {
				Type:         schema.TypeFloat,
				Required:     true,
				ValidateFunc: validation.FloatAtLeast(0),
			},

			"tags": tag.TagsSchema(),

			"alerts": {
				Type:        schema.TypeList,
				Required:    true,
				Description: "List with details how to notify about the alert. Support for Slack or email.",
				MaxItems:    1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"slack": {
							Type:     schema.TypeList,
							Optional: true,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"channel": {
										Type:             schema.TypeString,
										Required:         true,
										DiffSuppressFunc: util.CaseSensitive,
										Description:      "The Slack channel to send alerts to",
										ValidateFunc:     validation.StringIsNotEmpty,
									},
									"url": {
										Type:             schema.TypeString,
										Required:         true,
										DiffSuppressFunc: util.CaseSensitive,
										Description:      "The webhook URL for Slack",
										ValidateFunc:     validation.StringIsNotEmpty,
									},
								},
							},
						},
						"email": {
							Type:        schema.TypeList,
							Optional:    true,
							Description: "List of email addresses to sent notifications to",
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
						},
					},
				},
			},

			"entities": {
				Type:        schema.TypeSet,
				Optional:    true,
				MinItems:    1,
				Description: "The droplets to apply the alert policy to",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},

			"window": {
				Type:     schema.TypeString,
				Required: true,
				ValidateFunc: validation.StringInSlice([]string{
					"5m", "10m", "30m", "1h",
				}, false),
			},
		},
	}
}

func resourceDigitalOceanMonitorAlertCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	alertCreateRequest := &godo.AlertPolicyCreateRequest{
		Type:        d.Get("type").(string),
		Enabled:     godo.PtrTo(d.Get("enabled").(bool)),
		Description: d.Get("description").(string),
		Tags:        tag.ExpandTags(d.Get("tags").(*schema.Set).List()),
		Compare:     godo.AlertPolicyComp(d.Get("compare").(string)),
		Window:      d.Get("window").(string),
		Value:       float32(d.Get("value").(float64)),
		Entities:    expandEntities(d.Get("entities").(*schema.Set).List()),
		Alerts:      expandAlerts(alertsWithWriteOnlyFields(d)),
	}

	logReq := *alertCreateRequest
	logReq.Alerts.Slack = make([]godo.SlackDetails, len(alertCreateRequest.Alerts.Slack))
	for i, s := range alertCreateRequest.Alerts.Slack {
		if s.URL != "" {
			s.URL = "<redacted>"
		}
		logReq.Alerts.Slack[i] = s
	}
	log.Printf("[DEBUG] Alert Policy create configuration: %#v", logReq)
	alertPolicy, _, err := client.Monitoring.CreateAlertPolicy(context.Background(), alertCreateRequest)
	if err != nil {
		return diag.Errorf("Error creating Alert Policy: %s", err)
	}

	d.SetId(alertPolicy.UUID)
	log.Printf("[INFO] Alert Policy created, ID: %s", d.Id())

	return resourceDigitalOceanMonitorAlertRead(ctx, d, meta)
}

func alertsWithWriteOnlyFields(d *schema.ResourceData) []interface{} {
	root := map[string]interface{}{"alerts": d.Get("alerts")}
	util.ApplyWriteOnlyFields(d.GetRawConfig(), root, monitorAlertWriteOnlyFields)
	return root["alerts"].([]interface{})
}

func expandAlerts(config []interface{}) godo.Alerts {
	alertConfig := config[0].(map[string]interface{})
	alerts := godo.Alerts{
		Slack: ExpandSlack(alertConfig["slack"].([]interface{})),
		Email: ExpandEmail(alertConfig["email"].([]interface{})),
	}
	return alerts
}

func flattenAlerts(alerts godo.Alerts) []interface{} {
	return []interface{}{
		map[string]interface{}{
			"email": FlattenEmail(alerts.Email),
			"slack": FlattenSlack(alerts.Slack),
		},
	}
}

func ExpandSlack(slackChannels []interface{}) []godo.SlackDetails {
	if len(slackChannels) == 0 {
		return nil
	}

	expandedSlackChannels := make([]godo.SlackDetails, 0, len(slackChannels))

	for _, slackChannel := range slackChannels {
		slack := slackChannel.(map[string]interface{})
		n := godo.SlackDetails{
			Channel: slack["channel"].(string),
			URL:     slack["url"].(string),
		}

		expandedSlackChannels = append(expandedSlackChannels, n)
	}

	return expandedSlackChannels
}

func FlattenSlack(slackChannels []godo.SlackDetails) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(slackChannels))

	for _, slackChannel := range slackChannels {
		item := make(map[string]interface{})
		item["url"] = slackChannel.URL
		item["channel"] = slackChannel.Channel
		result = append(result, item)
	}

	return result
}

func ExpandEmail(config []interface{}) []string {
	if len(config) == 0 {
		return nil
	}
	emailList := make([]string, len(config))

	for i, v := range config {
		emailList[i] = v.(string)
	}

	return emailList
}

func FlattenEmail(emails []string) []string {
	if len(emails) == 0 {
		return nil
	}

	flattenedEmails := make([]string, 0)
	for _, v := range emails {
		if v != "" {
			flattenedEmails = append(flattenedEmails, v)
		}
	}

	return flattenedEmails
}

func expandEntities(config []interface{}) []string {
	alertEntities := make([]string, len(config))

	for i, v := range config {
		alertEntities[i] = v.(string)
	}

	return alertEntities
}

func resourceDigitalOceanMonitorAlertUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	updateRequest := &godo.AlertPolicyUpdateRequest{
		Type:        d.Get("type").(string),
		Enabled:     godo.PtrTo(d.Get("enabled").(bool)),
		Description: d.Get("description").(string),
		Tags:        tag.ExpandTags(d.Get("tags").(*schema.Set).List()),
		Compare:     godo.AlertPolicyComp(d.Get("compare").(string)),
		Window:      d.Get("window").(string),
		Value:       float32(d.Get("value").(float64)),
		Entities:    expandEntities(d.Get("entities").(*schema.Set).List()),
		Alerts:      expandAlerts(alertsWithWriteOnlyFields(d)),
	}

	_, _, err := client.Monitoring.UpdateAlertPolicy(ctx, d.Id(), updateRequest)
	if err != nil {
		return diag.Errorf("Error updating monitoring alert: %s", err)
	}

	return resourceDigitalOceanMonitorAlertRead(ctx, d, meta)
}

func resourceDigitalOceanMonitorAlertRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	alert, resp, err := client.Monitoring.GetAlertPolicy(ctx, d.Id())

	if err != nil {
		if resp != nil && resp.StatusCode == 404 {
			log.Printf("[DEBUG] Alert (%s) was not found - removing from state", d.Id())
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error reading Alert: %s", err)
	}

	d.SetId(alert.UUID)
	d.Set("description", alert.Description)
	d.Set("enabled", alert.Enabled)
	d.Set("compare", alert.Compare)
	alerts := flattenAlerts(alert.Alerts)
	util.KeepWriteOnlyFieldsOutOfState(d, map[string]interface{}{"alerts": alerts}, monitorAlertWriteOnlyFields)
	d.Set("alerts", alerts)
	d.Set("value", alert.Value)
	d.Set("window", alert.Window)
	d.Set("entities", alert.Entities)
	d.Set("tags", tag.FlattenTags(alert.Tags))
	d.Set("type", alert.Type)

	return nil
}

func resourceDigitalOceanMonitorAlertDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	log.Printf("[INFO] Deleting the monitor alert")
	_, err := client.Monitoring.DeleteAlertPolicy(context.Background(), d.Id())
	if err != nil {
		return diag.Errorf("Error deleting monitor alert: %s", err)
	}
	d.SetId("")
	return nil
}

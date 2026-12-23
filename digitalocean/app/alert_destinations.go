package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Component types that support alerts.
var alertComponentTypes = []string{"service", "worker", "job", "function"}

type managedAlert struct {
	component string
	alert     map[string]interface{}
	prior     *schema.Set
}

// readAlertDestinations sets the destinations on the flattened alerts. They are
// not part of the app spec and are only served by the alerts API. Only alerts
// that already have destinations in d are read, so that destinations managed
// outside of Terraform are left alone.
func readAlertDestinations(ctx context.Context, d *schema.ResourceData, client *godo.Client, appID string, spec []map[string]interface{}) error {
	if len(spec) == 0 {
		return nil
	}

	var managed []managedAlert
	collect := func(path, component string, alerts interface{}) {
		priorAlerts, _ := d.Get(path).([]interface{})
		for _, alert := range mapList(alerts) {
			prior := findAlert(priorAlerts, alert)
			if prior == nil {
				continue
			}
			destinations, ok := prior["destinations"].(*schema.Set)
			if !ok {
				continue
			}
			if emails, webhooks := extractEmailsAndSlackDestinations(destinations); len(emails) == 0 && len(webhooks) == 0 {
				continue
			}
			managed = append(managed, managedAlert{component: component, alert: alert, prior: destinations})
		}
	}

	collect("spec.0.alert", "", spec[0]["alert"])
	for _, componentType := range alertComponentTypes {
		priorComponents, _ := d.Get("spec.0." + componentType).([]interface{})
		for _, component := range mapList(spec[0][componentType]) {
			name, _ := component["name"].(string)
			// Match by name as the API may not preserve the component order.
			for i, p := range priorComponents {
				if prior, ok := p.(map[string]interface{}); ok && prior["name"] == name {
					collect(fmt.Sprintf("spec.0.%s.%d.alert", componentType, i), name, component["alert"])
					break
				}
			}
		}
	}

	if len(managed) == 0 {
		return nil
	}

	alerts, _, err := client.Apps.ListAlerts(ctx, appID)
	if err != nil {
		return err
	}

	for _, m := range managed {
		live := findLiveAlert(alerts, m.component, m.alert)
		if live == nil || (len(live.Emails) == 0 && len(live.SlackWebhooks) == 0) {
			continue
		}
		if sameDestinations(m.prior, live) {
			m.alert["destinations"] = m.prior.List()
		} else {
			m.alert["destinations"] = flattenAlertDestinations(live)
		}
	}

	return nil
}

// alertKey identifies an alert within a component. It accepts both flattened
// alerts and alerts read from d, whose value types differ.
func alertKey(alert map[string]interface{}) string {
	var value float32
	switch v := alert["value"].(type) {
	case float32:
		value = v
	case float64:
		value = float32(v)
	}
	text := func(k string) string {
		if v := alert[k]; v != nil {
			return fmt.Sprint(v)
		}
		return ""
	}
	return fmt.Sprintf("%s/%s/%s/%g", text("rule"), text("operator"), text("window"), value)
}

func findAlert(alerts []interface{}, want map[string]interface{}) map[string]interface{} {
	for _, a := range alerts {
		if alert, ok := a.(map[string]interface{}); ok && alertKey(alert) == alertKey(want) {
			return alert
		}
	}
	return nil
}

// findLiveAlert returns the component's alert for the same rule, preferring one
// whose thresholds match too. Alerts without a component name match any
// component, as the API may omit it; app and component rules do not overlap.
func findLiveAlert(alerts []*godo.AppAlert, component string, want map[string]interface{}) *godo.AppAlert {
	var sameRule *godo.AppAlert
	for _, alert := range alerts {
		if alert.Spec == nil || string(alert.Spec.Rule) != fmt.Sprint(want["rule"]) {
			continue
		}
		if alert.ComponentName != "" && alert.ComponentName != component {
			continue
		}
		if alertKey(flattenAppAlerts([]*godo.AppAlertSpec{alert.Spec})[0]) == alertKey(want) {
			return alert
		}
		if sameRule == nil {
			sameRule = alert
		}
	}
	return sameRule
}

// sameDestinations reports whether the alert has the given destinations, in any
// order.
func sameDestinations(destinations *schema.Set, alert *godo.AppAlert) bool {
	emails, webhooks := extractEmailsAndSlackDestinations(destinations)
	return slices.Equal(sortedDestinations(emails, webhooks), sortedDestinations(alert.Emails, alert.SlackWebhooks))
}

func sortedDestinations(emails []string, webhooks []*godo.AppAlertSlackWebhook) []string {
	destinations := make([]string, 0, len(emails)+len(webhooks))
	for _, email := range emails {
		destinations = append(destinations, fmt.Sprintf("email %q", email))
	}
	for _, webhook := range webhooks {
		destinations = append(destinations, fmt.Sprintf("slack %q %q", webhook.Channel, webhook.URL))
	}
	slices.Sort(destinations)
	return destinations
}

func flattenAlertDestinations(alert *godo.AppAlert) []interface{} {
	webhooks := make([]interface{}, len(alert.SlackWebhooks))
	for i, webhook := range alert.SlackWebhooks {
		webhooks[i] = map[string]interface{}{
			"channel": webhook.Channel,
			"url":     webhook.URL,
		}
	}
	emails := make([]interface{}, len(alert.Emails))
	for i, email := range alert.Emails {
		emails[i] = email
	}
	return []interface{}{map[string]interface{}{
		"emails":         emails,
		"slack_webhooks": webhooks,
	}}
}

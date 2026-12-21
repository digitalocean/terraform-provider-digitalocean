package app

import (
	"context"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/util"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Component types that support log destinations.
var logDestinationComponentTypes = []string{"service", "worker", "job", "function"}

var appWriteOnlyFields = func() []util.WriteOnlyField {
	var fields []util.WriteOnlyField
	for _, component := range logDestinationComponentTypes {
		destination := func(steps ...string) []string {
			return append([]string{"spec", "0", component, "*", "log_destination", "*"}, steps...)
		}
		fields = append(fields,
			util.WriteOnlyField{Block: destination("datadog", "0"), Attr: "api_key", Required: true},
			util.WriteOnlyField{Block: destination("logtail", "0"), Attr: "token", Required: true},
			util.WriteOnlyField{Block: destination("open_search", "0", "basic_auth", "0"), Attr: "password"},
		)
	}
	return fields
}()

func addWriteOnlyFields(spec map[string]*schema.Schema) {
	for _, component := range logDestinationComponentTypes {
		destination := elemSchema(elemSchema(spec, component), "log_destination")
		util.AddWriteOnlyAttr(elemSchema(destination, "datadog"), "api_key", "Datadog API key")
		util.AddWriteOnlyAttr(elemSchema(destination, "logtail"), "token", "Logtail token")
		util.AddWriteOnlyAttr(elemSchema(elemSchema(destination, "open_search"), "basic_auth"), "password", "Password for basic authentication")
	}
}

func elemSchema(s map[string]*schema.Schema, key string) map[string]*schema.Schema {
	return s[key].Elem.(*schema.Resource).Schema
}

func applyAppWriteOnlyFields(d *schema.ResourceData) []interface{} {
	root := map[string]interface{}{"spec": d.Get("spec")}
	util.ApplyWriteOnlyFields(d.GetRawConfig(), root, appWriteOnlyFields)
	return root["spec"].([]interface{})
}

func validateAppWriteOnlyFields(ctx context.Context, d *schema.ResourceDiff, meta interface{}) error {
	return util.ValidateWriteOnlyFields(d.GetRawConfig(), appWriteOnlyFields)
}

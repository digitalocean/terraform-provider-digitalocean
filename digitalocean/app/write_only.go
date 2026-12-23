package app

import (
	"context"
	"fmt"
	"sort"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/util"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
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

	spec["secret_env"] = appSpecSecretEnvSchema()
	for _, component := range envComponentTypes {
		elemSchema(spec, component)["secret_env"] = appSpecSecretEnvSchema()
	}
}

// Component types that support environment variables.
var envComponentTypes = []string{"service", "static_site", "worker", "job", "function"}

// appSpecSecretEnvSchema is a list rather than part of the env set because
// Terraform does not allow write-only attributes in set blocks.
func appSpecSecretEnvSchema() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Optional:    true,
		Description: "Secret environment variables whose values are write-only and never stored in state. Requires Terraform 1.11 or later.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"key": {
					Type:         schema.TypeString,
					Required:     true,
					ValidateFunc: validation.StringIsNotEmpty,
					Description:  "The name of the environment variable.",
				},
				"value_wo": {
					Type:        schema.TypeString,
					Required:    true,
					Sensitive:   true,
					WriteOnly:   true,
					Description: "The value of the environment variable, as a write-only argument that is never stored in state.",
				},
				"value_wo_version": {
					Type:         schema.TypeInt,
					Required:     true,
					ValidateFunc: validation.IntAtLeast(1),
					Description:  "Version of `value_wo`. Change this value to send a new value.",
				},
				"scope": {
					Type:     schema.TypeString,
					Optional: true,
					Default:  "RUN_AND_BUILD_TIME",
					ValidateFunc: validation.StringInSlice([]string{
						"UNSET",
						"RUN_TIME",
						"BUILD_TIME",
						"RUN_AND_BUILD_TIME",
					}, false),
					Description: "The visibility scope of the environment variable.",
				},
			},
		},
	}
}

func elemSchema(s map[string]*schema.Schema, key string) map[string]*schema.Schema {
	return s[key].Elem.(*schema.Resource).Schema
}

func applyAppWriteOnlyFields(d *schema.ResourceData) []interface{} {
	root := map[string]interface{}{"spec": d.Get("spec")}
	util.ApplyWriteOnlyFields(d.GetRawConfig(), root, appWriteOnlyFields)
	spec := root["spec"].([]interface{})
	addSecretEnvsToEnv(d.GetRawConfig(), spec)
	return spec
}

func validateAppWriteOnlyFields(ctx context.Context, d *schema.ResourceDiff, meta interface{}) error {
	if err := util.ValidateWriteOnlyFields(d.GetRawConfig(), appWriteOnlyFields); err != nil {
		return err
	}
	return validateSecretEnvs(d.GetRawConfig())
}

func forEachEnvHolder(spec []interface{}, fn func(path string, holder map[string]interface{})) {
	for i, s := range spec {
		app, ok := s.(map[string]interface{})
		if !ok {
			continue
		}
		fn(fmt.Sprintf("spec.%d", i), app)
		for _, component := range envComponentTypes {
			for j, c := range mapList(app[component]) {
				fn(fmt.Sprintf("spec.%d.%s.%d", i, component, j), c)
			}
		}
	}
}

// configEnvHolders is keyed by the same paths as forEachEnvHolder.
func configEnvHolders(config cty.Value) map[string]cty.Value {
	holders := map[string]cty.Value{}
	for i, app := range configList(config, "spec") {
		holders[fmt.Sprintf("spec.%d", i)] = app
		for _, component := range envComponentTypes {
			for j, c := range configList(app, component) {
				holders[fmt.Sprintf("spec.%d.%s.%d", i, component, j)] = c
			}
		}
	}
	return holders
}

// Write-only values never reach d.Get, so they are read from the raw configuration.
func addSecretEnvsToEnv(config cty.Value, spec []interface{}) {
	holders := configEnvHolders(config)
	forEachEnvHolder(spec, func(path string, holder map[string]interface{}) {
		secrets := mapList(holder["secret_env"])
		envs, ok := holder["env"].(*schema.Set)
		if len(secrets) == 0 || !ok {
			return
		}
		values := configList(holders[path], "secret_env")
		merged := schema.NewSet(envs.F, envs.List())
		for i, secret := range secrets {
			if i >= len(values) {
				break
			}
			v := configAttr(values[i], "value_wo")
			if v.IsNull() || !v.IsKnown() {
				continue
			}
			merged.Add(map[string]interface{}{
				"key":   secret["key"],
				"value": v.AsString(),
				"scope": secret["scope"],
				"type":  "SECRET",
			})
		}
		holder["env"] = merged
	})
}

// An entry missing from the API, or no longer a secret, is dropped so the next
// plan restores it.
func keepSecretEnvsOutOfEnv(d *schema.ResourceData, spec []map[string]interface{}) {
	items := make([]interface{}, len(spec))
	for i, s := range spec {
		items[i] = s
	}
	forEachEnvHolder(items, func(path string, holder map[string]interface{}) {
		// Data sources share flatteners and have no secret_env.
		managed, _ := d.Get(path + ".secret_env").([]interface{})
		if len(managed) == 0 {
			return
		}

		remote := map[string]map[string]interface{}{}
		var rest []interface{}
		hash := schema.HashResource(appSpecEnvSchema())
		if envs, ok := holder["env"].(*schema.Set); ok {
			hash = envs.F
			for _, e := range envs.List() {
				env := e.(map[string]interface{})
				if key, _ := env["key"].(string); env["type"] == "SECRET" && isSecretEnvKey(managed, key) {
					remote[key] = env
					continue
				}
				rest = append(rest, env)
			}
		}

		secrets := make([]interface{}, 0, len(managed))
		for _, m := range managed {
			secret, ok := m.(map[string]interface{})
			if !ok {
				continue
			}
			env, found := remote[secret["key"].(string)]
			if !found {
				continue
			}
			secrets = append(secrets, map[string]interface{}{
				"key":              env["key"],
				"scope":            env["scope"],
				"value_wo_version": secret["value_wo_version"],
			})
		}

		holder["env"] = schema.NewSet(hash, rest)
		holder["secret_env"] = secrets
	})
}

func isSecretEnvKey(managed []interface{}, key string) bool {
	for _, m := range managed {
		if secret, ok := m.(map[string]interface{}); ok && secret["key"] == key {
			return true
		}
	}
	return false
}

func validateSecretEnvs(config cty.Value) error {
	holders := configEnvHolders(config)
	paths := make([]string, 0, len(holders))
	for path := range holders {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	for _, path := range paths {
		holder := holders[path]
		seen := map[string]bool{}
		for _, env := range configList(holder, "env") {
			if key := configAttr(env, "key"); !key.IsNull() && key.IsKnown() {
				seen[key.AsString()] = true
			}
		}
		for _, secret := range configList(holder, "secret_env") {
			key := configAttr(secret, "key")
			if key.IsNull() || !key.IsKnown() {
				continue
			}
			if seen[key.AsString()] {
				return fmt.Errorf("%s: environment variable %q is set more than once across env and secret_env", path, key.AsString())
			}
			seen[key.AsString()] = true
		}
	}
	return nil
}

func configList(v cty.Value, attr string) []cty.Value {
	l := configAttr(v, attr)
	if l.IsNull() || !l.IsKnown() || !l.CanIterateElements() {
		return nil
	}
	return l.AsValueSlice()
}

func configAttr(v cty.Value, attr string) cty.Value {
	if v == cty.NilVal || v.IsNull() || !v.IsKnown() || !v.Type().IsObjectType() || !v.Type().HasAttribute(attr) {
		return cty.NullVal(cty.DynamicPseudoType)
	}
	return v.GetAttr(attr)
}

func mapList(v interface{}) []map[string]interface{} {
	switch l := v.(type) {
	case []map[string]interface{}:
		return l
	case []interface{}:
		maps := make([]map[string]interface{}, 0, len(l))
		for _, item := range l {
			if m, ok := item.(map[string]interface{}); ok {
				maps = append(maps, m)
			}
		}
		return maps
	}
	return nil
}

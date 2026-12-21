package util

import (
	"strings"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var testWriteOnlyFields = []WriteOnlyField{
	{Block: []string{"outer", "*", "inner", "0"}, Attr: "secret", Required: true},
}

func testWriteOnlyResource() *schema.Resource {
	inner := map[string]*schema.Schema{
		"name":   {Type: schema.TypeString, Optional: true},
		"secret": {Type: schema.TypeString, Required: true, Description: "A secret."},
	}
	AddWriteOnlyAttr(inner, "secret", "A secret")
	return &schema.Resource{Schema: map[string]*schema.Schema{
		"outer": {
			Type:     schema.TypeList,
			Optional: true,
			Elem: &schema.Resource{Schema: map[string]*schema.Schema{
				"inner": {
					Type:     schema.TypeList,
					Optional: true,
					MaxItems: 1,
					Elem:     &schema.Resource{Schema: inner},
				},
			}},
		},
	}}
}

// testConfig builds a raw configuration with one outer block per inner block.
func testConfig(t *testing.T, inners ...map[string]cty.Value) cty.Value {
	t.Helper()
	ty := testWriteOnlyResource().CoreConfigSchema().ImpliedType()
	innerTy := ty.AttributeType("outer").ElementType().AttributeType("inner").ElementType()

	outers := make([]cty.Value, 0, len(inners))
	for _, attrs := range inners {
		vals := map[string]cty.Value{}
		for name, attrTy := range innerTy.AttributeTypes() {
			if v, ok := attrs[name]; ok {
				vals[name] = v
			} else {
				vals[name] = cty.NullVal(attrTy)
			}
		}
		outers = append(outers, cty.ObjectVal(map[string]cty.Value{
			"inner": cty.ListVal([]cty.Value{cty.ObjectVal(vals)}),
		}))
	}
	return cty.ObjectVal(map[string]cty.Value{"outer": cty.ListVal(outers)})
}

func TestAddWriteOnlyAttr(t *testing.T) {
	inner := testWriteOnlyResource().Schema["outer"].Elem.(*schema.Resource).Schema["inner"].Elem.(*schema.Resource).Schema

	if inner["secret"].Required || !inner["secret"].Optional {
		t.Error("secret should become optional")
	}
	if wo := inner["secret_wo"]; !wo.WriteOnly || !wo.Sensitive || wo.Computed {
		t.Errorf("secret_wo = %+v, expected write-only and sensitive", wo)
	}
	if v := inner["secret_wo_version"]; v.Type != schema.TypeInt || v.WriteOnly {
		t.Errorf("secret_wo_version = %+v, expected a plain int", v)
	}
	if err := testWriteOnlyResource().InternalValidate(nil, true); err != nil {
		t.Errorf("schema is invalid: %s", err)
	}
}

func TestAddWriteOnlyAttrCopiesValidation(t *testing.T) {
	block := map[string]*schema.Schema{
		"checked":   {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringIsNotEmpty},
		"unchecked": {Type: schema.TypeString, Optional: true},
	}
	AddWriteOnlyAttr(block, "checked", "Checked")
	AddWriteOnlyAttr(block, "unchecked", "Unchecked")

	if block["checked_wo"].ValidateFunc == nil {
		t.Error("checked_wo should validate like checked")
	}
	if block["unchecked_wo"].ValidateFunc != nil {
		t.Error("unchecked_wo should accept the same values as unchecked")
	}
}

func TestValidateWriteOnlyFields(t *testing.T) {
	for name, tc := range map[string]struct {
		inner   map[string]cty.Value
		wantErr string
	}{
		"plain value": {
			inner: map[string]cty.Value{"secret": cty.StringVal("x")},
		},
		"write-only with version": {
			inner: map[string]cty.Value{"secret_wo": cty.StringVal("x"), "secret_wo_version": cty.NumberIntVal(1)},
		},
		"write-only from another resource": {
			inner: map[string]cty.Value{"secret_wo": cty.UnknownVal(cty.String), "secret_wo_version": cty.NumberIntVal(1)},
		},
		"both values": {
			inner:   map[string]cty.Value{"secret": cty.StringVal("x"), "secret_wo": cty.StringVal("y"), "secret_wo_version": cty.NumberIntVal(1)},
			wantErr: "outer.1.inner.0: only one of secret or secret_wo can be set",
		},
		"write-only without version": {
			inner:   map[string]cty.Value{"secret_wo": cty.StringVal("x")},
			wantErr: "outer.1.inner.0: secret_wo_version is required with secret_wo",
		},
		"version without write-only": {
			inner:   map[string]cty.Value{"secret": cty.StringVal("x"), "secret_wo_version": cty.NumberIntVal(1)},
			wantErr: "outer.1.inner.0: secret_wo_version can only be set with secret_wo",
		},
		"neither value": {
			inner:   map[string]cty.Value{"name": cty.StringVal("x")},
			wantErr: "outer.1.inner.0: one of secret or secret_wo is required",
		},
	} {
		t.Run(name, func(t *testing.T) {
			config := testConfig(t, map[string]cty.Value{"secret": cty.StringVal("ok")}, tc.inner)
			err := ValidateWriteOnlyFields(config, testWriteOnlyFields)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error = %v, expected %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateWriteOnlyFieldsSkipsUnknownBlocks(t *testing.T) {
	ty := testWriteOnlyResource().CoreConfigSchema().ImpliedType()
	config := cty.ObjectVal(map[string]cty.Value{"outer": cty.UnknownVal(ty.AttributeType("outer"))})
	if err := ValidateWriteOnlyFields(config, testWriteOnlyFields); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if err := ValidateWriteOnlyFields(cty.NullVal(ty), testWriteOnlyFields); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
}

func TestApplyWriteOnlyFields(t *testing.T) {
	config := testConfig(t,
		map[string]cty.Value{"secret": cty.StringVal("plain")},
		map[string]cty.Value{"secret_wo": cty.StringVal("write-only"), "secret_wo_version": cty.NumberIntVal(1)},
	)
	root := map[string]interface{}{"outer": []interface{}{
		map[string]interface{}{"inner": []interface{}{map[string]interface{}{"secret": "plain"}}},
		map[string]interface{}{"inner": []interface{}{map[string]interface{}{"secret": ""}}},
	}}

	ApplyWriteOnlyFields(config, root, testWriteOnlyFields)

	for i, want := range []string{"plain", "write-only"} {
		got := root["outer"].([]interface{})[i].(map[string]interface{})["inner"].([]interface{})[0].(map[string]interface{})["secret"]
		if got != want {
			t.Errorf("outer.%d secret = %v, expected %q", i, got, want)
		}
	}
}

func TestKeepWriteOnlyFieldsOutOfState(t *testing.T) {
	r := testWriteOnlyResource()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"outer": []interface{}{
		map[string]interface{}{"inner": []interface{}{map[string]interface{}{"secret": "plain"}}},
		map[string]interface{}{"inner": []interface{}{map[string]interface{}{"secret_wo_version": 2}}},
	}})
	flattened := []map[string]interface{}{
		{"inner": []interface{}{map[string]interface{}{"secret": "plain"}}},
		{"inner": []interface{}{map[string]interface{}{"secret": "returned-by-api"}}},
	}

	KeepWriteOnlyFieldsOutOfState(d, map[string]interface{}{"outer": flattened}, testWriteOnlyFields)

	first := flattened[0]["inner"].([]interface{})[0].(map[string]interface{})
	if first["secret"] != "plain" {
		t.Errorf("plain secret = %v, expected it kept", first["secret"])
	}
	if _, ok := first["secret_wo_version"]; ok {
		t.Error("plain block got a version")
	}
	second := flattened[1]["inner"].([]interface{})[0].(map[string]interface{})
	if second["secret"] != "" {
		t.Errorf("write-only secret = %v, expected it dropped", second["secret"])
	}
	if second["secret_wo_version"] != 2 {
		t.Errorf("secret_wo_version = %v, expected 2", second["secret_wo_version"])
	}
}

func TestKeepWriteOnlyFieldsOutOfStateWithoutVersionAttribute(t *testing.T) {
	d := schema.TestResourceDataRaw(t, map[string]*schema.Schema{
		"outer": {Type: schema.TypeList, Computed: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"inner": {Type: schema.TypeList, Computed: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{
				"secret": {Type: schema.TypeString, Computed: true},
			}}},
		}}},
	}, map[string]interface{}{})
	flattened := []map[string]interface{}{{"inner": []interface{}{map[string]interface{}{"secret": "returned-by-api"}}}}

	KeepWriteOnlyFieldsOutOfState(d, map[string]interface{}{"outer": flattened}, testWriteOnlyFields)

	if got := flattened[0]["inner"].([]interface{})[0].(map[string]interface{})["secret"]; got != "returned-by-api" {
		t.Errorf("secret = %v, expected it kept for a schema without versions", got)
	}
}

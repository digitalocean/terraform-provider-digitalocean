package util

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// WriteOnlyField is a secret attribute inside nested blocks that can also be
// set through a write-only <Attr>_wo argument, re-sent when
// <Attr>_wo_version changes.
type WriteOnlyField struct {
	// Block is the path from the resource root to the block holding Attr.
	// A "*" step matches every element of a list.
	Block []string
	Attr  string
	// Required reports whether the block needs Attr or <Attr>_wo.
	Required bool
}

// AddWriteOnlyAttr adds <attr>_wo and <attr>_wo_version next to attr and makes
// attr optional, since either form may now be used.
func AddWriteOnlyAttr(block map[string]*schema.Schema, attr, what string) {
	plain := block[attr]
	plain.Required = false
	plain.Optional = true
	plain.Description = strings.TrimSpace(plain.Description + fmt.Sprintf(" This value is stored in state; use `%s_wo` to avoid that.", attr))

	block[attr+"_wo"] = &schema.Schema{
		Type:             schema.TypeString,
		Optional:         true,
		Sensitive:        true,
		WriteOnly:        true,
		ValidateFunc:     plain.ValidateFunc,
		ValidateDiagFunc: plain.ValidateDiagFunc,
		Description:      fmt.Sprintf("%s as a write-only argument that is never stored in state. Requires Terraform 1.11 or later.", what),
	}
	block[attr+"_wo_version"] = &schema.Schema{
		Type:         schema.TypeInt,
		Optional:     true,
		ValidateFunc: validation.IntAtLeast(1),
		Description:  fmt.Sprintf("Version of `%s_wo`. Required with it; change this value to send a new value.", attr),
	}
}

// ValidateWriteOnlyFields checks the raw configuration. Nested blocks can't
// use ConflictsWith or RequiredWith, so the rules are enforced here.
func ValidateWriteOnlyFields(config cty.Value, fields []WriteOnlyField) error {
	for _, f := range fields {
		var err error
		walkConfigBlocks(config, f.Block, nil, func(path []string, block cty.Value) {
			if err != nil {
				return
			}
			at := strings.Join(path, ".")
			plain := attrSet(block, f.Attr)
			wo := attrSet(block, f.Attr+"_wo")
			version := attrSet(block, f.Attr+"_wo_version")
			switch {
			case plain && wo:
				err = fmt.Errorf("%s: only one of %s or %s_wo can be set", at, f.Attr, f.Attr)
			case wo && !version:
				err = fmt.Errorf("%s: %s_wo_version is required with %s_wo", at, f.Attr, f.Attr)
			case version && !wo:
				err = fmt.Errorf("%s: %s_wo_version can only be set with %s_wo", at, f.Attr, f.Attr)
			case f.Required && !plain && !wo:
				err = fmt.Errorf("%s: one of %s or %s_wo is required", at, f.Attr, f.Attr)
			}
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// ApplyWriteOnlyFields copies write-only values from the raw configuration
// into root, the value of d.Get keyed by its top-level attribute, so they are
// sent to the API. Write-only values never reach d.Get.
func ApplyWriteOnlyFields(config cty.Value, root map[string]interface{}, fields []WriteOnlyField) {
	for _, f := range fields {
		walkConfigBlocks(config, f.Block, nil, func(path []string, block cty.Value) {
			v := block.GetAttr(f.Attr + "_wo")
			if v.IsNull() || !v.IsKnown() {
				return
			}
			if m := mapAt(root, path); m != nil {
				m[f.Attr] = v.AsString()
			}
		})
	}
}

// KeepWriteOnlyFieldsOutOfState drops values the API returns for attributes
// set through <Attr>_wo and carries <Attr>_wo_version over from config or
// state. root is the flattened API response keyed by its top-level attribute.
func KeepWriteOnlyFieldsOutOfState(d *schema.ResourceData, root map[string]interface{}, fields []WriteOnlyField) {
	for _, f := range fields {
		walkMapBlocks(root, f.Block, nil, func(path []string, block map[string]interface{}) {
			// Data sources share flatteners and have no version attribute.
			version, _ := d.Get(strings.Join(path, ".") + "." + f.Attr + "_wo_version").(int)
			if version == 0 {
				return
			}
			block[f.Attr] = ""
			block[f.Attr+"_wo_version"] = version
		})
	}
}

func attrSet(block cty.Value, attr string) bool {
	if !block.Type().HasAttribute(attr) {
		return false
	}
	return !block.GetAttr(attr).IsNull()
}

func walkConfigBlocks(v cty.Value, steps, path []string, fn func([]string, cty.Value)) {
	if v.IsNull() || !v.IsKnown() {
		return
	}
	if len(steps) == 0 {
		fn(path, v)
		return
	}
	step := steps[0]
	ty := v.Type()
	if ty.IsObjectType() {
		if ty.HasAttribute(step) {
			walkConfigBlocks(v.GetAttr(step), steps[1:], extend(path, step), fn)
		}
		return
	}
	if !ty.IsListType() && !ty.IsTupleType() {
		return
	}
	for i := 0; i < v.LengthInt(); i++ {
		if step != "*" && step != strconv.Itoa(i) {
			continue
		}
		walkConfigBlocks(v.Index(cty.NumberIntVal(int64(i))), steps[1:], extend(path, strconv.Itoa(i)), fn)
	}
}

func walkMapBlocks(v interface{}, steps, path []string, fn func([]string, map[string]interface{})) {
	if len(steps) == 0 {
		if m, ok := v.(map[string]interface{}); ok {
			fn(path, m)
		}
		return
	}
	step := steps[0]
	if m, ok := v.(map[string]interface{}); ok {
		if next, ok := m[step]; ok {
			walkMapBlocks(next, steps[1:], extend(path, step), fn)
		}
		return
	}
	for i, item := range listItems(v) {
		if step != "*" && step != strconv.Itoa(i) {
			continue
		}
		walkMapBlocks(item, steps[1:], extend(path, strconv.Itoa(i)), fn)
	}
}

func mapAt(root map[string]interface{}, path []string) map[string]interface{} {
	var found map[string]interface{}
	walkMapBlocks(root, path, nil, func(_ []string, m map[string]interface{}) { found = m })
	return found
}

func listItems(v interface{}) []interface{} {
	switch l := v.(type) {
	case []interface{}:
		return l
	case []map[string]interface{}:
		items := make([]interface{}, len(l))
		for i, m := range l {
			items[i] = m
		}
		return items
	}
	return nil
}

func extend(path []string, step string) []string {
	return append(append(make([]string, 0, len(path)+1), path...), step)
}

package database

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func skipCredentialsSchema() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeBool,
		Optional:    true,
		Description: "When true, passwords and connection URIs are not stored in state.",
	}
}

// clearSkippedCredentials empties the given attributes when skip_credentials
// is set. Data sources share the setters and have no skip_credentials.
func clearSkippedCredentials(d *schema.ResourceData, keys ...string) {
	if skip, _ := d.Get("skip_credentials").(bool); !skip {
		return
	}
	for _, k := range keys {
		d.Set(k, "")
	}
}

func computedIfSkipCredentialsChanges(keys ...string) schema.CustomizeDiffFunc {
	return func(ctx context.Context, d *schema.ResourceDiff, meta interface{}) error {
		if !d.HasChange("skip_credentials") {
			return nil
		}
		for _, k := range keys {
			if err := d.SetNewComputed(k); err != nil {
				return err
			}
		}
		return nil
	}
}

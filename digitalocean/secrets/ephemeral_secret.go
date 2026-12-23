package secrets

import (
	"context"
	"fmt"
	"net/http"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ ephemeral.EphemeralResourceWithConfigure = (*secretEphemeralResource)(nil)

// NewSecretEphemeralResource returns an ephemeral resource that reads the
// latest version of a secret without persisting its values to the Terraform
// plan or state. Its values can be passed to write-only arguments, other
// ephemeral resources, and provider configuration.
func NewSecretEphemeralResource() ephemeral.EphemeralResource {
	return &secretEphemeralResource{}
}

type secretEphemeralResource struct {
	client *godo.Client
}

type secretEphemeralModel struct {
	Name    types.String `tfsdk:"name"`
	Region  types.String `tfsdk:"region"`
	Version types.Int64  `tfsdk:"version"`
	Values  types.Map    `tfsdk:"values"`
}

func (r *secretEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret"
}

func (r *secretEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads the latest version of a DigitalOcean Secrets Manager secret without storing it in Terraform state. The values can only be used where Terraform does not persist them, such as write-only arguments, other ephemeral resources, and provider configuration. Requires Terraform 1.10 or later.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the secret.",
			},
			"region": schema.StringAttribute{
				Required:    true,
				Description: "The region slug the secret is stored in, for example nyc3.",
			},
			"version": schema.Int64Attribute{
				Computed:    true,
				Description: "The version of the secret that was read.",
			},
			"values": schema.MapAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Sensitive:   true,
				Description: "The secret's key/value pairs.",
			},
		},
	}
}

func (r *secretEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	meta, ok := req.ProviderData.(*config.CombinedConfig)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *config.CombinedConfig, got %T.", req.ProviderData))
		return
	}

	r.client = meta.GodoClient()
}

func (r *secretEphemeralResource) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider not configured", "The DigitalOcean provider client is nil.")
		return
	}

	var data secretEphemeralModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := data.Name.ValueString()
	region := data.Region.ValueString()

	secret, apiResp, err := r.client.Secrets.Get(ctx, name, region)
	if err != nil {
		if statusCode(apiResp) == http.StatusNotFound {
			resp.Diagnostics.AddError("Secret not found", fmt.Sprintf("Secret %q was not found in region %s.", name, region))
			return
		}
		resp.Diagnostics.AddError("Error reading secret", err.Error())
		return
	}
	if secret == nil {
		resp.Diagnostics.AddError("Error reading secret", fmt.Sprintf("The API returned no secret for %q in region %s.", name, region))
		return
	}

	// The API answers a read of a soft-deleted secret with its metadata and no
	// values. Returning that as an empty result would let a configuration run
	// on with an empty secret, so it is an error.
	if secret.DeleteRequestedAt != nil {
		resp.Diagnostics.AddError("Secret is scheduled for deletion", scheduledForDeletionDetail(name, region))
		return
	}
	if len(secret.Values) == 0 {
		resp.Diagnostics.AddError("Secret has no values", fmt.Sprintf("The API returned no values for secret %q in region %s.", name, region))
		return
	}

	values, diags := types.MapValueFrom(ctx, types.StringType, secret.Values)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.Version = types.Int64Value(int64(secret.Version))
	data.Values = values

	resp.Diagnostics.Append(resp.Result.Set(ctx, &data)...)
}

package database

import (
	"context"
	"fmt"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ ephemeral.EphemeralResourceWithConfigure = (*databaseMetricsCredentialsEphemeralResource)(nil)

// NewDatabaseMetricsCredentialsEphemeralResource returns an ephemeral resource
// that reads database metrics credentials without persisting them to state.
func NewDatabaseMetricsCredentialsEphemeralResource() ephemeral.EphemeralResource {
	return &databaseMetricsCredentialsEphemeralResource{}
}

type databaseMetricsCredentialsEphemeralResource struct {
	client *godo.Client
}

type databaseMetricsCredentialsEphemeralModel struct {
	Username types.String `tfsdk:"username"`
	Password types.String `tfsdk:"password"`
}

func (r *databaseMetricsCredentialsEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database_metrics_credentials"
}

func (r *databaseMetricsCredentialsEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads the credentials for the account's database metrics endpoints without storing them in Terraform state.",
		Attributes: map[string]schema.Attribute{
			"username": schema.StringAttribute{
				Computed:    true,
				Description: "The username for the database metrics endpoints.",
			},
			"password": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "The password for the database metrics endpoints.",
			},
		},
	}
}

func (r *databaseMetricsCredentialsEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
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

func (r *databaseMetricsCredentialsEphemeralResource) Open(ctx context.Context, _ ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider not configured", "The DigitalOcean provider client is nil.")
		return
	}

	creds, _, err := r.client.Databases.GetMetricsCredentials(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving database metrics credentials", err.Error())
		return
	}
	if creds == nil {
		resp.Diagnostics.AddError("Error retrieving database metrics credentials", "The API returned no metrics credentials.")
		return
	}

	data := databaseMetricsCredentialsEphemeralModel{
		Username: stringValueOrNull(creds.BasicAuthUsername),
		Password: stringValueOrNull(creds.BasicAuthPassword),
	}

	resp.Diagnostics.Append(resp.Result.Set(ctx, &data)...)
}

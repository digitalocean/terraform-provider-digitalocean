package registry

import (
	"context"
	"fmt"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ephemeralExpirySecondsDefault = 3600

var _ ephemeral.EphemeralResourceWithConfigure = (*dockerCredentialsEphemeralResource)(nil)

// NewDockerCredentialsEphemeralResource returns an ephemeral resource that
// fetches container registry Docker credentials without persisting them to state.
func NewDockerCredentialsEphemeralResource() ephemeral.EphemeralResource {
	return &dockerCredentialsEphemeralResource{}
}

type dockerCredentialsEphemeralResource struct {
	client *godo.Client
}

type dockerCredentialsModel struct {
	RegistryName             types.String `tfsdk:"registry_name"`
	Write                    types.Bool   `tfsdk:"write"`
	ExpirySeconds            types.Int64  `tfsdk:"expiry_seconds"`
	DockerCredentials        types.String `tfsdk:"docker_credentials"`
	CredentialExpirationTime types.String `tfsdk:"credential_expiration_time"`
}

func (r *dockerCredentialsEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_container_registry_docker_credentials"
}

func (r *dockerCredentialsEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches Docker credentials for a DigitalOcean container registry without storing them in Terraform state.",
		Attributes: map[string]schema.Attribute{
			"registry_name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the container registry.",
			},
			"write": schema.BoolAttribute{
				Optional:    true,
				Description: "Whether the credentials allow pushing to the registry. Defaults to false (read-only).",
			},
			"expiry_seconds": schema.Int64Attribute{
				Optional:    true,
				Description: fmt.Sprintf("The duration in seconds that the credentials will be valid, between 1 and %d. Defaults to %d.", expirySecondsDefault, ephemeralExpirySecondsDefault),
			},
			"docker_credentials": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "The Docker config JSON containing the registry credentials.",
			},
			"credential_expiration_time": schema.StringAttribute{
				Computed:    true,
				Description: "The date and time when the credentials expire.",
			},
		},
	}
}

func (r *dockerCredentialsEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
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

func (r *dockerCredentialsEphemeralResource) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider not configured", "The DigitalOcean provider client is nil.")
		return
	}

	var data dockerCredentialsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	expirySeconds := ephemeralExpirySecondsDefault
	if !data.ExpirySeconds.IsNull() {
		v := data.ExpirySeconds.ValueInt64()
		if v < 1 || v > expirySecondsDefault {
			resp.Diagnostics.AddError("Invalid expiry_seconds", fmt.Sprintf("expiry_seconds must be between 1 and %d, got %d.", expirySecondsDefault, v))
			return
		}
		expirySeconds = int(v)
	}

	issuedAt := time.Now().UTC()
	dockerConfigJSON, err := generateDockerCredentials(data.Write.ValueBool(), expirySeconds, r.client, data.RegistryName.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving container registry Docker credentials", err.Error())
		return
	}

	data.DockerCredentials = types.StringValue(dockerConfigJSON)
	data.CredentialExpirationTime = types.StringValue(issuedAt.Add(time.Duration(expirySeconds) * time.Second).Format(time.RFC3339))

	resp.Diagnostics.Append(resp.Result.Set(ctx, &data)...)
}

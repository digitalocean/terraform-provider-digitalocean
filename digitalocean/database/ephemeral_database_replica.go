package database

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

var _ ephemeral.EphemeralResourceWithConfigure = (*databaseReplicaEphemeralResource)(nil)

// NewDatabaseReplicaEphemeralResource returns an ephemeral resource that reads
// database read replica credentials without persisting them to state.
func NewDatabaseReplicaEphemeralResource() ephemeral.EphemeralResource {
	return &databaseReplicaEphemeralResource{}
}

type databaseReplicaEphemeralResource struct {
	client *godo.Client
}

type databaseReplicaEphemeralModel struct {
	ClusterID   types.String `tfsdk:"cluster_id"`
	Name        types.String `tfsdk:"name"`
	UUID        types.String `tfsdk:"uuid"`
	Region      types.String `tfsdk:"region"`
	Host        types.String `tfsdk:"host"`
	PrivateHost types.String `tfsdk:"private_host"`
	Port        types.Int64  `tfsdk:"port"`
	Database    types.String `tfsdk:"database"`
	User        types.String `tfsdk:"user"`
	Password    types.String `tfsdk:"password"`
	URI         types.String `tfsdk:"uri"`
	PrivateURI  types.String `tfsdk:"private_uri"`
}

func (r *databaseReplicaEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database_replica"
}

func (r *databaseReplicaEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads a DigitalOcean database read replica's credentials without storing them in Terraform state. Use the digitalocean_database_replica data source for non-sensitive metadata.",
		Attributes: map[string]schema.Attribute{
			"cluster_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the source database cluster.",
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the read replica.",
			},
			"uuid": schema.StringAttribute{
				Computed:    true,
				Description: "The unique identifier of the read replica.",
			},
			"region": schema.StringAttribute{
				Computed:    true,
				Description: "The region slug where the read replica is running.",
			},
			"host": schema.StringAttribute{
				Computed:    true,
				Description: "The public hostname for the read replica.",
			},
			"private_host": schema.StringAttribute{
				Computed:    true,
				Description: "The private hostname for the read replica.",
			},
			"port": schema.Int64Attribute{
				Computed:    true,
				Description: "The port for the read replica.",
			},
			"database": schema.StringAttribute{
				Computed:    true,
				Description: "The name of the default database.",
			},
			"user": schema.StringAttribute{
				Computed:    true,
				Description: "The default database user.",
			},
			"password": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "The password for the default database user.",
			},
			"uri": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "The public connection URI for the read replica.",
			},
			"private_uri": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "The private connection URI for the read replica.",
			},
		},
	}
}

func (r *databaseReplicaEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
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

func (r *databaseReplicaEphemeralResource) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider not configured", "The DigitalOcean provider client is nil.")
		return
	}

	var data databaseReplicaEphemeralModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	clusterID := data.ClusterID.ValueString()
	name := data.Name.ValueString()

	replica, apiResp, err := r.client.Databases.GetReplica(ctx, clusterID, name)
	if err != nil {
		if apiResp != nil && apiResp.StatusCode == http.StatusNotFound {
			resp.Diagnostics.AddError("Database replica not found", fmt.Sprintf("Read replica %q was not found in cluster %s.", name, clusterID))
			return
		}
		resp.Diagnostics.AddError("Error retrieving database replica", err.Error())
		return
	}
	if replica == nil {
		resp.Diagnostics.AddError("Error retrieving database replica", fmt.Sprintf("The API returned no read replica for %q in cluster %s.", name, clusterID))
		return
	}

	if err := populateDatabaseReplicaEphemeralModel(&data, replica); err != nil {
		resp.Diagnostics.AddError("Error building database replica credentials", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.Result.Set(ctx, &data)...)
}

func populateDatabaseReplicaEphemeralModel(data *databaseReplicaEphemeralModel, replica *godo.DatabaseReplica) error {
	data.UUID = stringValueOrNull(replica.ID)
	data.Region = stringValueOrNull(replica.Region)

	info, err := buildEphemeralConnectionInfo(replica.Connection, replica.PrivateConnection)
	if err != nil {
		return err
	}

	data.Host = info.Host
	data.PrivateHost = info.PrivateHost
	data.Port = info.Port
	data.Database = info.Database
	data.User = info.User
	data.Password = info.Password
	data.URI = info.URI
	data.PrivateURI = info.PrivateURI

	return nil
}

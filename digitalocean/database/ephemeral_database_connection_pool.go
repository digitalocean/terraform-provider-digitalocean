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

var _ ephemeral.EphemeralResourceWithConfigure = (*databaseConnectionPoolEphemeralResource)(nil)

// NewDatabaseConnectionPoolEphemeralResource returns an ephemeral resource that
// reads database connection pool credentials without persisting them to state.
func NewDatabaseConnectionPoolEphemeralResource() ephemeral.EphemeralResource {
	return &databaseConnectionPoolEphemeralResource{}
}

type databaseConnectionPoolEphemeralResource struct {
	client *godo.Client
}

type databaseConnectionPoolEphemeralModel struct {
	ClusterID   types.String `tfsdk:"cluster_id"`
	Name        types.String `tfsdk:"name"`
	User        types.String `tfsdk:"user"`
	Mode        types.String `tfsdk:"mode"`
	Size        types.Int64  `tfsdk:"size"`
	DBName      types.String `tfsdk:"db_name"`
	Host        types.String `tfsdk:"host"`
	PrivateHost types.String `tfsdk:"private_host"`
	Port        types.Int64  `tfsdk:"port"`
	Password    types.String `tfsdk:"password"`
	URI         types.String `tfsdk:"uri"`
	PrivateURI  types.String `tfsdk:"private_uri"`
}

func (r *databaseConnectionPoolEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database_connection_pool"
}

func (r *databaseConnectionPoolEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads a DigitalOcean database connection pool's credentials without storing them in Terraform state. Use the digitalocean_database_connection_pool data source for non-sensitive metadata.",
		Attributes: map[string]schema.Attribute{
			"cluster_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the source database cluster.",
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the connection pool.",
			},
			"user": schema.StringAttribute{
				Computed:    true,
				Description: "The database user the connection pool connects as.",
			},
			"mode": schema.StringAttribute{
				Computed:    true,
				Description: "The PGBouncer transaction mode for the connection pool.",
			},
			"size": schema.Int64Attribute{
				Computed:    true,
				Description: "The number of connections in the pool.",
			},
			"db_name": schema.StringAttribute{
				Computed:    true,
				Description: "The database the connection pool connects to.",
			},
			"host": schema.StringAttribute{
				Computed:    true,
				Description: "The public hostname for the connection pool.",
			},
			"private_host": schema.StringAttribute{
				Computed:    true,
				Description: "The private hostname for the connection pool.",
			},
			"port": schema.Int64Attribute{
				Computed:    true,
				Description: "The port for the connection pool.",
			},
			"password": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "The password for the connection pool's user.",
			},
			"uri": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "The public connection URI for the connection pool.",
			},
			"private_uri": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "The private connection URI for the connection pool.",
			},
		},
	}
}

func (r *databaseConnectionPoolEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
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

func (r *databaseConnectionPoolEphemeralResource) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider not configured", "The DigitalOcean provider client is nil.")
		return
	}

	var data databaseConnectionPoolEphemeralModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	clusterID := data.ClusterID.ValueString()
	name := data.Name.ValueString()

	pool, apiResp, err := r.client.Databases.GetPool(ctx, clusterID, name)
	if err != nil {
		if apiResp != nil && apiResp.StatusCode == http.StatusNotFound {
			resp.Diagnostics.AddError("Database connection pool not found", fmt.Sprintf("Connection pool %q was not found in cluster %s.", name, clusterID))
			return
		}
		resp.Diagnostics.AddError("Error retrieving database connection pool", err.Error())
		return
	}
	if pool == nil {
		resp.Diagnostics.AddError("Error retrieving database connection pool", fmt.Sprintf("The API returned no connection pool for %q in cluster %s.", name, clusterID))
		return
	}

	if err := populateDatabaseConnectionPoolEphemeralModel(&data, pool); err != nil {
		resp.Diagnostics.AddError("Error building connection pool credentials", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.Result.Set(ctx, &data)...)
}

func populateDatabaseConnectionPoolEphemeralModel(data *databaseConnectionPoolEphemeralModel, pool *godo.DatabasePool) error {
	data.User = stringValueOrNull(pool.User)
	data.Mode = stringValueOrNull(pool.Mode)
	data.Size = types.Int64Value(int64(pool.Size))
	data.DBName = stringValueOrNull(pool.Database)

	info, err := buildEphemeralConnectionInfo(pool.Connection, pool.PrivateConnection)
	if err != nil {
		return err
	}

	data.Host = info.Host
	data.PrivateHost = info.PrivateHost
	data.Port = info.Port
	data.Password = info.Password
	data.URI = info.URI
	data.PrivateURI = info.PrivateURI

	return nil
}

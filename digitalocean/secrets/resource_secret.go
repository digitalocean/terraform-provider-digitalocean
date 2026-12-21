package secrets

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = (*secretResource)(nil)
	_ resource.ResourceWithConfigure      = (*secretResource)(nil)
	_ resource.ResourceWithImportState    = (*secretResource)(nil)
	_ resource.ResourceWithValidateConfig = (*secretResource)(nil)
)

// NewSecretResource returns the digitalocean_secret resource. Secret values
// are write-only, so they are sent to the API but never stored in the plan or
// the Terraform state.
func NewSecretResource() resource.Resource {
	return &secretResource{}
}

type secretResource struct {
	client *godo.Client
}

type secretModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Region          types.String `tfsdk:"region"`
	ValuesWO        types.Map    `tfsdk:"values_wo"`
	ValuesWOVersion types.Int64  `tfsdk:"values_wo_version"`
	Version         types.Int64  `tfsdk:"version"`
	CreatedAt       types.String `tfsdk:"created_at"`
	UpdatedAt       types.String `tfsdk:"updated_at"`
}

func (r *secretResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret"
}

func (r *secretResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a DigitalOcean Secrets Manager secret. The secret values are write-only: they are sent to the API when the secret is created or rotated, and are never stored in the Terraform plan or state. Requires Terraform 1.11 or later. Use the digitalocean_secret ephemeral resource to read the values.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The ID of the secret, in the form region,name.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:      true,
				Description:   "The name of the secret. Changing it replaces the secret.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"region": schema.StringAttribute{
				Required:      true,
				Description:   "The region slug the secret is stored in, for example nyc3. Changing it replaces the secret.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"values_wo": schema.MapAttribute{
				ElementType: types.StringType,
				Required:    true,
				Sensitive:   true,
				WriteOnly:   true,
				Description: "The secret's key/value pairs, as a write-only argument that is never stored in the plan or state. At least one key is required. Changing it has no effect unless values_wo_version also changes. Requires Terraform 1.11 or later.",
			},
			"values_wo_version": schema.Int64Attribute{
				Required:    true,
				Description: "Version of values_wo. Terraform cannot detect a change to a write-only value, so change this number to write the current values_wo as a new version of the secret.",
			},
			"version": schema.Int64Attribute{
				Computed:    true,
				Description: "The current version of the secret, as reported by the API.",
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				Description:   "When the secret was created.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				Computed:    true,
				Description: "When the secret was last updated.",
			},
		},
	}
}

func (r *secretResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *secretResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var values types.Map
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("values_wo"), &values)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if values.IsNull() || values.IsUnknown() {
		return
	}
	if len(values.Elements()) == 0 {
		resp.Diagnostics.AddAttributeError(path.Root("values_wo"), "Invalid values_wo", "values_wo must contain at least one key.")
		return
	}

	// A null value cannot be sent to the API. Catch it here, with the key in the
	// error, instead of failing during the apply. An unknown value is fine: it
	// is known by the time the secret is written.
	for key, value := range values.Elements() {
		if value.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("values_wo").AtMapKey(key), "Invalid values_wo", fmt.Sprintf("The value for key %q is null. Every key in values_wo needs a string value.", key))
		}
	}
}

func (r *secretResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if !r.requireClient(&resp.Diagnostics) {
		return
	}

	var plan secretModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	values, ok := configValues(ctx, req.Config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() || !ok {
		return
	}

	name := plan.Name.ValueString()
	region := plan.Region.ValueString()

	result, apiResp, err := r.client.Secrets.Create(ctx, &godo.SecretCreateRequest{
		Name:   name,
		Region: region,
		Values: values,
	})
	if err != nil {
		if statusCode(apiResp) == http.StatusConflict {
			r.diagnoseCreateConflict(ctx, name, region, err, &resp.Diagnostics)
			return
		}
		resp.Diagnostics.AddError("Error creating secret", err.Error())
		return
	}

	plan.ID = types.StringValue(secretID(region, name))
	plan.Version = types.Int64Value(int64(result.Version))
	r.refreshTimestamps(ctx, &plan, &resp.Diagnostics)

	resp.Diagnostics.Append(setState(ctx, &resp.State, &plan)...)
}

func (r *secretResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if !r.requireClient(&resp.Diagnostics) {
		return
	}

	var state secretModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	secret, apiResp, err := r.client.Secrets.Get(ctx, state.Name.ValueString(), state.Region.ValueString())
	if err != nil {
		if statusCode(apiResp) == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading secret", err.Error())
		return
	}

	// A soft-deleted secret is gone as far as Terraform is concerned. Its name
	// stays reserved by the API, which is reported if it is created again.
	if secret.DeleteRequestedAt != nil {
		resp.State.RemoveResource(ctx)
		return
	}

	state.ID = types.StringValue(secretID(state.Region.ValueString(), state.Name.ValueString()))
	state.Version = types.Int64Value(int64(secret.Version))
	state.CreatedAt = stringOrNull(secret.CreatedAt)
	state.UpdatedAt = stringOrNull(secret.UpdatedAt)

	resp.Diagnostics.Append(setState(ctx, &resp.State, &state)...)
}

func (r *secretResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if !r.requireClient(&resp.Diagnostics) {
		return
	}

	var plan secretModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	values, ok := configValues(ctx, req.Config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() || !ok {
		return
	}

	name := plan.Name.ValueString()
	region := plan.Region.ValueString()

	// The API updates with check-and-set: it must be given the secret's current
	// version, and rejects the write if the secret has changed since. This is
	// the API's own version, not values_wo_version. Reading the current version
	// here means a change made outside Terraform since the plan is overwritten,
	// and only a change in the moment between this read and the write is
	// rejected.
	current, apiResp, err := r.client.Secrets.Get(ctx, name, region)
	if err != nil {
		if statusCode(apiResp) == http.StatusNotFound {
			resp.Diagnostics.AddError("Secret not found", fmt.Sprintf("Secret %q was not found in region %s. Run terraform apply again to recreate it.", name, region))
			return
		}
		resp.Diagnostics.AddError("Error reading secret before update", err.Error())
		return
	}
	if current.DeleteRequestedAt != nil {
		resp.Diagnostics.AddError("Secret is scheduled for deletion", scheduledForDeletionDetail(name, region))
		return
	}

	result, _, err := r.client.Secrets.Update(ctx, name, &godo.SecretUpdateRequest{
		Region:  region,
		Version: current.Version,
		Values:  values,
	})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error updating secret",
			fmt.Sprintf("%s\n\nTerraform writes on top of the secret's current version. If the secret changed between Terraform reading that version and writing, the API rejects the write. Run terraform apply again to retry.", err),
		)
		return
	}

	plan.ID = types.StringValue(secretID(region, name))
	plan.Version = types.Int64Value(int64(result.Version))
	r.refreshTimestamps(ctx, &plan, &resp.Diagnostics)

	resp.Diagnostics.Append(setState(ctx, &resp.State, &plan)...)
}

func (r *secretResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if !r.requireClient(&resp.Diagnostics) {
		return
	}

	var state secretModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The API soft-deletes: the secret's name stays reserved until it is purged.
	apiResp, err := r.client.Secrets.Delete(ctx, state.Name.ValueString(), state.Region.ValueString())
	if err != nil {
		switch statusCode(apiResp) {
		case http.StatusNotFound:
			// Already gone.
			return
		case http.StatusConflict:
			// Already scheduled for deletion.
			return
		}
		resp.Diagnostics.AddError("Error deleting secret", err.Error())
	}
}

func (r *secretResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, ",", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError("Unexpected import ID", fmt.Sprintf("Expected the import ID in the form region,name, got %q.", req.ID))
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("region"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), parts[1])...)
}

func (r *secretResource) requireClient(diags *diag.Diagnostics) bool {
	if r.client == nil {
		diags.AddError("Provider not configured", "The DigitalOcean provider client is nil.")
		return false
	}
	return true
}

// diagnoseCreateConflict explains a 409 from Create. The API answers 409 both
// when the name is in use and when it belongs to a soft-deleted secret, with
// the same generic body, so the secret is looked up to tell the two apart.
func (r *secretResource) diagnoseCreateConflict(ctx context.Context, name, region string, createErr error, diags *diag.Diagnostics) {
	existing, _, err := r.client.Secrets.Get(ctx, name, region)
	switch {
	case err != nil:
		diags.AddError("Error creating secret", createErr.Error())
	case existing.DeleteRequestedAt != nil:
		diags.AddError("Secret is scheduled for deletion", scheduledForDeletionDetail(name, region))
	default:
		diags.AddError(
			"Secret already exists",
			fmt.Sprintf("A secret named %q already exists in region %s. To manage it with Terraform, import it with: terraform import digitalocean_secret.<resource name> %s", name, region, secretID(region, name)),
		)
	}
}

// refreshTimestamps fills created_at and updated_at after a write. The write
// responses do not carry them, and a failed lookup must not fail an apply that
// already changed the secret, so it is reported as a warning and the next
// refresh fills them in.
//
// Only values that are still unknown are filled in. Terraform rejects an apply
// whose result differs from a value it already planned, and on an update
// created_at is planned from state.
func (r *secretResource) refreshTimestamps(ctx context.Context, model *secretModel, diags *diag.Diagnostics) {
	var createdAt, updatedAt types.String

	secret, _, err := r.client.Secrets.Get(ctx, model.Name.ValueString(), model.Region.ValueString())
	if err != nil {
		diags.AddWarning("Could not read secret timestamps", fmt.Sprintf("The secret was written, but reading it back failed: %s. Unknown timestamps are left empty and will be set on the next refresh.", err))
		createdAt, updatedAt = types.StringNull(), types.StringNull()
	} else {
		createdAt, updatedAt = stringOrNull(secret.CreatedAt), stringOrNull(secret.UpdatedAt)
	}

	if model.CreatedAt.IsUnknown() {
		model.CreatedAt = createdAt
	}
	if model.UpdatedAt.IsUnknown() {
		model.UpdatedAt = updatedAt
	}
}

// configValues reads values_wo from the configuration. Write-only values are
// not part of the plan or the state, so the configuration is the only source.
func configValues(ctx context.Context, cfg tfsdk.Config, diags *diag.Diagnostics) (map[string]string, bool) {
	var values types.Map
	diags.Append(cfg.GetAttribute(ctx, path.Root("values_wo"), &values)...)
	if diags.HasError() {
		return nil, false
	}
	if values.IsNull() || values.IsUnknown() {
		diags.AddAttributeError(path.Root("values_wo"), "Missing values_wo", "values_wo must be set to a known value when the secret is written.")
		return nil, false
	}

	out := make(map[string]string, len(values.Elements()))
	diags.Append(values.ElementsAs(ctx, &out, false)...)
	if diags.HasError() {
		return nil, false
	}
	return out, true
}

// setState writes the model to state with values_wo forced to null, so that
// secret material can never be persisted even if a caller passes it in.
func setState(ctx context.Context, state *tfsdk.State, model *secretModel) diag.Diagnostics {
	model.ValuesWO = types.MapNull(types.StringType)
	return state.Set(ctx, model)
}

func scheduledForDeletionDetail(name, region string) string {
	return fmt.Sprintf(
		"The secret %q in region %s was deleted and is scheduled for purge, and its name is still reserved. Restore it with the Secrets API (POST /v2/security/secrets/%s/restore?region=%s) or choose a different name. Terraform does not restore secrets automatically, because that would bring back the old values.",
		name, region, url.PathEscape(name), url.QueryEscape(region),
	)
}

func secretID(region, name string) string {
	return region + "," + name
}

func stringOrNull(value string) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(value)
}

func statusCode(resp *godo.Response) int {
	if resp == nil || resp.Response == nil {
		return 0
	}
	return resp.StatusCode
}

package ads

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/structure"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// ResourceDigitalOceanADSDataFlow returns the digitalocean_ads_data_flow
// resource. Replica counts and the manifest update in place through PATCH;
// desired_replicas = 0 pauses the data flow and a positive count resumes it.
func ResourceDigitalOceanADSDataFlow() *schema.Resource {
	s := dataFlowComputedSchema()
	delete(s, "id")
	s["region"] = &schema.Schema{
		Type:         schema.TypeString,
		Required:     true,
		ForceNew:     true,
		Description:  "DigitalOcean region slug of the workspace",
		ValidateFunc: validation.NoZeroValues,
	}
	s["workspace_id"] = &schema.Schema{
		Type:         schema.TypeString,
		Required:     true,
		ForceNew:     true,
		Description:  "UUID of the workspace the data flow runs in",
		ValidateFunc: validation.NoZeroValues,
	}
	s["manifest"] = &schema.Schema{
		Type:             schema.TypeString,
		Required:         true,
		Description:      "Launch document for the data flow, as a JSON object. Changes are sent as a merge patch.",
		ValidateFunc:     validateManifest,
		DiffSuppressFunc: structure.SuppressJsonDiff,
	}
	s["name"] = &schema.Schema{
		Type:         schema.TypeString,
		Optional:     true,
		Computed:     true,
		ForceNew:     true,
		Description:  "Name of the data flow. Defaults to the name in the manifest.",
		ValidateFunc: validation.NoZeroValues,
	}
	s["image_ref"] = &schema.Schema{
		Type:         schema.TypeString,
		Optional:     true,
		Computed:     true,
		ForceNew:     true,
		Description:  "Container image the data flow runs. May instead be set in the manifest.",
		ValidateFunc: validation.NoZeroValues,
	}
	s["desired_replicas"] = &schema.Schema{
		Type:         schema.TypeInt,
		Optional:     true,
		Computed:     true,
		Description:  "Number of replicas to run. 0 pauses the data flow; a positive value resumes it.",
		ValidateFunc: validation.IntAtLeast(0),
	}
	s["max_replicas"] = &schema.Schema{
		Type:         schema.TypeInt,
		Optional:     true,
		Computed:     true,
		Description:  "Upper bound on replicas. When not set, it defaults to desired_replicas and is raised to match whenever desired_replicas goes above it.",
		ValidateFunc: validation.IntAtLeast(1),
	}

	return &schema.Resource{
		CreateContext: resourceDigitalOceanADSDataFlowCreate,
		ReadContext:   resourceDigitalOceanADSDataFlowRead,
		UpdateContext: resourceDigitalOceanADSDataFlowUpdate,
		DeleteContext: resourceDigitalOceanADSDataFlowDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceDigitalOceanADSDataFlowImport,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(30 * time.Minute),
			Update: schema.DefaultTimeout(30 * time.Minute),
			Delete: schema.DefaultTimeout(30 * time.Minute),
		},
		CustomizeDiff: customizeDataFlowDiff,
		Schema:        s,
	}
}

// customizeDataFlowDiff marks the attributes an in-place update changes as
// unknown. Left alone, the plan carries their prior values forward and any
// expression reading them after apply sees the pre-update value.
func customizeDataFlowDiff(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	if d.Id() == "" {
		return nil
	}
	// HasChange ignores DiffSuppressFunc, so compare the manifests as JSON.
	oldManifest, newManifest := d.GetChange("manifest")
	manifestChanged := !structure.SuppressJsonDiff("manifest", oldManifest.(string), newManifest.(string), nil)

	var keys []string
	if manifestChanged || d.HasChanges("desired_replicas", "max_replicas") {
		keys = append(keys, "state", "desired_state", "last_error", "updated_at")
	}
	if manifestChanged {
		keys = append(keys, "spec", "tarball_requested", "tarball_attached")
	}
	// An unconfigured max_replicas is whatever the API derives from the count.
	if d.HasChange("desired_replicas") {
		if v, diags := d.GetRawConfigAt(cty.GetAttrPath("max_replicas")); !diags.HasError() && v.IsNull() {
			keys = append(keys, "max_replicas")
		}
	}
	for _, k := range keys {
		if err := d.SetNewComputed(k); err != nil {
			return err
		}
	}
	return nil
}

func dataFlowLocation(d *schema.ResourceData) (region, workspace string) {
	return d.Get("region").(string), d.Get("workspace_id").(string)
}

func expandDataFlowCreateRequest(d *schema.ResourceData) (*godo.ADSDataFlowCreateRequest, map[string]interface{}, error) {
	manifest, err := parseManifest(d.Get("manifest").(string))
	if err != nil {
		return nil, nil, err
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		return nil, nil, err
	}
	region, workspace := dataFlowLocation(d)
	req := &godo.ADSDataFlowCreateRequest{
		Region:    region,
		Workspace: workspace,
		Manifest:  raw,
	}
	if v, ok := d.GetOk("name"); ok {
		req.Name = v.(string)
	}
	if v, ok := d.GetOk("image_ref"); ok {
		req.ImageRef = v.(string)
	}
	if v, ok := d.GetOk("desired_replicas"); ok {
		req.DesiredReplicas = int32(v.(int))
	}
	if v, ok := d.GetOk("max_replicas"); ok {
		req.MaxReplicas = int32(v.(int))
	}
	return req, manifest, nil
}

// configuredZeroReplicas reports an explicit desired_replicas = 0, which
// GetOk cannot tell apart from an unset value.
func configuredZeroReplicas(d *schema.ResourceData) bool {
	v, diags := d.GetRawConfigAt(cty.GetAttrPath("desired_replicas"))
	if diags.HasError() || v.IsNull() || !v.IsKnown() {
		return false
	}
	return v.AsBigFloat().Sign() == 0
}

func pendingTarballWarning(id string) diag.Diagnostic {
	return diag.Diagnostic{
		Severity: diag.Warning,
		Summary:  fmt.Sprintf("ADS data flow %s is pending", id),
		Detail: "The function-chain tarball named in the manifest has not been uploaded, so the data flow " +
			"stays pending. Upload and attach the tarball with doctl or the API; it starts provisioning once attached.",
	}
}

func resourceDigitalOceanADSDataFlowCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	if configuredZeroReplicas(d) {
		return diag.Errorf("desired_replicas must be at least 1 when creating a data flow; set it to 0 afterwards to pause")
	}
	req, manifest, err := expandDataFlowCreateRequest(d)
	if err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[DEBUG] ADS data flow create request: name=%q workspace=%q region=%q", req.Name, req.Workspace, req.Region)
	resp, _, err := client.ADS.CreateDataFlow(ctx, req)
	if err != nil {
		return diag.Errorf("Error creating ADS data flow in workspace %s (%s): %s", req.Workspace, req.Region, err)
	}
	d.SetId(resp.UUID)
	log.Printf("[INFO] ADS data flow created, ID: %s", d.Id())

	var diags diag.Diagnostics
	switch {
	case resp.Upload != nil:
		diags = append(diags, pendingTarballWarning(d.Id()))
	case manifestNamesTarball(manifest):
		df, err := waitForDataFlowState(ctx, client, req.Region, req.Workspace, d.Id(), dataFlowStateActive, d.Timeout(schema.TimeoutCreate))
		if err != nil {
			return diag.Errorf("Error waiting for ADS data flow (%s) to become active: %s", d.Id(), err)
		}
		if err := setDataFlowAttributes(d, df); err != nil {
			return diag.FromErr(err)
		}
		return diags
	}

	// A manifest without a tarball stays pending after create, so there is
	// no active state to wait for.
	return append(diags, resourceDigitalOceanADSDataFlowRead(ctx, d, meta)...)
}

func resourceDigitalOceanADSDataFlowRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	region, workspace := dataFlowLocation(d)
	df, resp, err := client.ADS.GetDataFlow(ctx, region, workspace, d.Id())
	if err != nil {
		if isNotFound(resp) {
			log.Printf("[WARN] ADS data flow (%s) not found - removing from state", d.Id())
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error retrieving ADS data flow (%s): %s", d.Id(), err)
	}

	if err := setDataFlowAttributes(d, df); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func resourceDigitalOceanADSDataFlowUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()
	region, workspace := dataFlowLocation(d)
	timeout := d.Timeout(schema.TimeoutUpdate)
	var diags diag.Diagnostics

	if d.HasChange("manifest") {
		oldRaw, newRaw := d.GetChange("manifest")
		// An imported data flow has no manifest in state; the API's stored
		// document differs from the author manifest, so there is nothing to
		// diff against. Record the configured manifest without sending it.
		if oldRaw.(string) != "" {
			upload, err := patchDataFlowManifest(ctx, client, region, workspace, d.Id(), oldRaw.(string), newRaw.(string), timeout)
			if err != nil {
				return diag.Errorf("Error updating manifest of ADS data flow (%s): %s", d.Id(), err)
			}
			if upload {
				diags = append(diags, pendingTarballWarning(d.Id()))
			}
		}
	}

	if d.HasChanges("desired_replicas", "max_replicas") {
		observed, err := updateDataFlowReplicas(ctx, client, d, region, workspace, timeout)
		if err != nil {
			return diag.Errorf("Error updating replicas of ADS data flow (%s): %s", d.Id(), err)
		}
		if observed != nil {
			if err := setDataFlowAttributes(d, observed); err != nil {
				return append(diags, diag.FromErr(err)...)
			}
			return diags
		}
	}

	return append(diags, resourceDigitalOceanADSDataFlowRead(ctx, d, meta)...)
}

// patchDataFlowManifest sends the merge patch between two manifests. It
// reports whether the API answered with a tarball upload grant.
func patchDataFlowManifest(ctx context.Context, client *godo.Client, region, workspace, id, oldManifest, newManifest string, timeout time.Duration) (bool, error) {
	oldDoc, err := parseManifest(oldManifest)
	if err != nil {
		return false, err
	}
	newDoc, err := parseManifest(newManifest)
	if err != nil {
		return false, err
	}
	patch := mergePatch(oldDoc, newDoc)
	if len(patch) == 0 {
		return false, nil
	}
	raw, err := json.Marshal(patch)
	if err != nil {
		return false, err
	}

	var upload bool
	err = retryOnConflict(ctx, timeout, func() (*godo.Response, error) {
		out, resp, err := client.ADS.UpdateDataFlow(ctx, &godo.ADSDataFlowUpdateRequest{
			Region:    region,
			Workspace: workspace,
			ID:        id,
			Manifest:  raw,
		})
		if err == nil {
			upload = out.Upload != nil
		}
		return resp, err
	})
	return upload, err
}

// updateDataFlowReplicas maps replica changes onto the API: 0 pauses through
// PATCH, leaving 0 resumes through the resume action, and any other change
// scales through PATCH. Scaling and pausing require an active data flow.
// Pause and resume return the data flow their wait observed; a plain scale
// does not wait and returns nil.
func updateDataFlowReplicas(ctx context.Context, client *godo.Client, d *schema.ResourceData, region, workspace string, timeout time.Duration) (*godo.ADSDataFlow, error) {
	oldDesired, newDesired := d.GetChange("desired_replicas")
	from, to := oldDesired.(int), newDesired.(int)
	// 0 omits max_replicas from the PATCH. The API keeps its stored max and
	// rejects a count above it, so an unconfigured max is raised to the count.
	var maxReplicas int32
	if d.HasChange("max_replicas") {
		maxReplicas = int32(d.Get("max_replicas").(int))
	}
	if raw, diags := d.GetRawConfigAt(cty.GetAttrPath("max_replicas")); !diags.HasError() && raw.IsNull() {
		if oldMax, _ := d.GetChange("max_replicas"); to > oldMax.(int) {
			maxReplicas = int32(to)
		}
	}
	maxChanged := maxReplicas > 0

	scale := func(desired *int32, upper int32) error {
		return retryOnConflict(ctx, timeout, func() (*godo.Response, error) {
			_, resp, err := client.ADS.UpdateDataFlow(ctx, &godo.ADSDataFlowUpdateRequest{
				Region:          region,
				Workspace:       workspace,
				ID:              d.Id(),
				DesiredReplicas: desired,
				MaxReplicas:     upper,
			})
			return resp, err
		})
	}

	switch {
	case to == 0 && from != 0:
		if maxChanged {
			if err := scale(nil, maxReplicas); err != nil {
				return nil, err
			}
		}
		zero := int32(0)
		if err := scale(&zero, 0); err != nil {
			return nil, err
		}
		return waitForDataFlowState(ctx, client, region, workspace, d.Id(), dataFlowStatePaused, timeout)

	case from == 0 && to > 0:
		err := retryOnConflict(ctx, timeout, func() (*godo.Response, error) {
			return client.ADS.ResumeDataFlow(ctx, region, workspace, d.Id())
		})
		if err != nil {
			return nil, err
		}
		df, err := waitForDataFlowState(ctx, client, region, workspace, d.Id(), dataFlowStateActive, timeout)
		if err != nil {
			return nil, err
		}
		if int(df.DesiredReplicas) == to && !maxChanged {
			return df, nil
		}
		desired := int32(to)
		if err := scale(&desired, maxReplicas); err != nil {
			return nil, err
		}
		// The resume wait saw the stored count, so wait for the API to
		// report the scale rather than record the earlier observation.
		return waitForDataFlow(ctx, client, region, workspace, d.Id(), func(df *godo.ADSDataFlow) bool {
			return df.State == dataFlowStateActive && int(df.DesiredReplicas) == to &&
				(!maxChanged || df.MaxReplicas == maxReplicas)
		}, timeout)

	case to == 0:
		// Still paused; a max_replicas change cannot apply until resumed.
		return nil, fmt.Errorf("max_replicas cannot change while the data flow is paused; resume it first")

	default:
		desired := int32(to)
		return nil, scale(&desired, maxReplicas)
	}
}

func resourceDigitalOceanADSDataFlowDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()
	region, workspace := dataFlowLocation(d)

	resp, err := client.ADS.DeleteDataFlow(ctx, region, workspace, d.Id())
	if err != nil {
		if isNotFound(resp) {
			return nil
		}
		return diag.Errorf("Error deleting ADS data flow (%s): %s", d.Id(), err)
	}

	if err := waitForDataFlowGone(ctx, client, region, workspace, d.Id(), d.Timeout(schema.TimeoutDelete)); err != nil {
		return diag.Errorf("Error waiting for ADS data flow (%s) to be deleted: %s", d.Id(), err)
	}
	log.Printf("[INFO] ADS data flow deleted, ID: %s", d.Id())
	return nil
}

// resourceDigitalOceanADSDataFlowImport accepts "region,workspace_id,id"
// because every data flow API call is addressed by region and workspace.
func resourceDigitalOceanADSDataFlowImport(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	parts := strings.Split(d.Id(), ",")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return nil, fmt.Errorf("import ID must be in the form 'region,workspace_id,id', got %q", d.Id())
	}
	for k, v := range map[string]string{"region": parts[0], "workspace_id": parts[1]} {
		if err := d.Set(k, v); err != nil {
			return nil, err
		}
	}
	d.SetId(parts[2])
	return []*schema.ResourceData{d}, nil
}

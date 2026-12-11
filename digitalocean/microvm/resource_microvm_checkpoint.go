package microvm

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// ResourceDigitalOceanMicroVMCheckpoint returns the
// digitalocean_microvm_checkpoint resource schema.
func ResourceDigitalOceanMicroVMCheckpoint() *schema.Resource {
	recordSchema := microVMCheckpointSchema()
	recordSchema["microvm_id"] = &schema.Schema{
		Type:         schema.TypeString,
		Optional:     true,
		ForceNew:     true,
		ExactlyOneOf: []string{"microvm_id", "source"},
		Description:  "ID of the running MicroVM to checkpoint. Exactly one of microvm_id or source must be set.",
		ValidateFunc: validation.NoZeroValues,
	}
	// The block is not ForceNew so that rotating the registry password does
	// not replace the checkpoint; oci_ref inside it is.
	recordSchema["source"] = &schema.Schema{
		Type:         schema.TypeList,
		Optional:     true,
		MaxItems:     1,
		ExactlyOneOf: []string{"microvm_id", "source"},
		Description:  "Container image to prepare the checkpoint from, pulled and unpacked but not started. Exactly one of microvm_id or source must be set.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"oci_ref": {
					Type:         schema.TypeString,
					Required:     true,
					ForceNew:     true,
					Description:  "OCI reference of the container image",
					ValidateFunc: validation.NoZeroValues,
				},
				"registry_credential": {
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Description: "Login for a private image in a registry other than DigitalOcean Container Registry. Used for the one image pull and never returned by the API.",
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"username": {
								Type:         schema.TypeString,
								Required:     true,
								Description:  "Registry user name",
								ValidateFunc: validation.NoZeroValues,
							},
							"password": {
								Type:         schema.TypeString,
								Required:     true,
								Sensitive:    true,
								Description:  "Registry password or token",
								ValidateFunc: validation.NoZeroValues,
							},
						},
					},
				},
			},
		},
	}
	recordSchema["region"] = &schema.Schema{
		Type:          schema.TypeString,
		Optional:      true,
		Computed:      true,
		ForceNew:      true,
		ConflictsWith: []string{"microvm_id"},
		Description:   "Region slug to prepare the checkpoint in. Required with source; computed for a checkpoint of a MicroVM.",
		ValidateFunc:  validation.NoZeroValues,
	}
	recordSchema["size"] = &schema.Schema{
		Type:          schema.TypeList,
		Optional:      true,
		Computed:      true,
		ForceNew:      true,
		MaxItems:      1,
		ConflictsWith: []string{"microvm_id"},
		Description:   "Guest size MicroVMs created from the checkpoint get. Required with source; computed for a checkpoint of a MicroVM.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"cpu": {
					Type:         schema.TypeInt,
					Required:     true,
					ForceNew:     true,
					Description:  "Number of vCPUs",
					ValidateFunc: validation.IntAtLeast(1),
				},
				"memory": {
					Type:         schema.TypeInt,
					Required:     true,
					ForceNew:     true,
					Description:  "Memory in MiB",
					ValidateFunc: validation.IntAtLeast(1),
				},
				"disk": {
					Type:        schema.TypeInt,
					Computed:    true,
					Description: "Attached disk in GB",
				},
			},
		},
	}
	recordSchema["name"] = &schema.Schema{
		Type:         schema.TypeString,
		Optional:     true,
		Computed:     true,
		ForceNew:     true,
		Description:  "Human-readable name for the checkpoint",
		ValidateFunc: validation.NoZeroValues,
	}
	delete(recordSchema, "id")

	return &schema.Resource{
		CreateContext: resourceDigitalOceanMicroVMCheckpointCreate,
		ReadContext:   resourceDigitalOceanMicroVMCheckpointRead,
		// Only source.0.registry_credential updates in place, and it is used
		// for the one image pull, so there is nothing to send.
		UpdateContext: resourceDigitalOceanMicroVMCheckpointRead,
		DeleteContext: resourceDigitalOceanMicroVMCheckpointDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(10 * time.Minute),
			Delete: schema.DefaultTimeout(5 * time.Minute),
		},
		Schema: recordSchema,
	}
}

func resourceDigitalOceanMicroVMCheckpointCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	var cp *godo.MicroVMCheckpoint
	if _, ok := d.GetOk("source"); ok {
		req, err := expandCheckpointFromImageRequest(d)
		if err != nil {
			return diag.FromErr(err)
		}
		cp, _, err = client.MicroVMs.CreateCheckpointFromImage(ctx, req)
		if err != nil {
			return diag.Errorf("Error preparing MicroVM checkpoint from image (%s): %s", req.Source.OCIRef, err)
		}
	} else {
		microVMID := d.Get("microvm_id").(string)
		req := &godo.MicroVMCheckpointCreateRequest{}
		if v, ok := d.GetOk("name"); ok {
			req.Name = v.(string)
		}
		var err error
		cp, _, err = client.MicroVMs.CreateCheckpoint(ctx, microVMID, req)
		if err != nil {
			return diag.Errorf("Error creating checkpoint of MicroVM (%s): %s", microVMID, err)
		}
	}

	d.SetId(cp.ID)
	log.Printf("[INFO] MicroVM checkpoint created, ID: %s", d.Id())

	stateConf := &retry.StateChangeConf{
		Pending: []string{
			string(godo.MicroVMCheckpointStatusUnknown),
			string(godo.MicroVMCheckpointStatusCreating),
		},
		Target:     []string{string(godo.MicroVMCheckpointStatusAvailable)},
		Refresh:    microVMCheckpointStatusRefreshFunc(ctx, client, d.Id()),
		Timeout:    d.Timeout(schema.TimeoutCreate),
		Delay:      5 * time.Second,
		MinTimeout: 3 * time.Second,
	}
	if _, err := stateConf.WaitForStateContext(ctx); err != nil {
		return diag.Errorf("Error waiting for MicroVM checkpoint (%s) to become available: %s", d.Id(), err)
	}

	return resourceDigitalOceanMicroVMCheckpointRead(ctx, d, meta)
}

func resourceDigitalOceanMicroVMCheckpointRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	cp, resp, err := client.MicroVMs.GetCheckpoint(ctx, d.Id())
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			log.Printf("[WARN] MicroVM checkpoint (%s) not found - removing from state", d.Id())
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error retrieving MicroVM checkpoint: %s", err)
	}

	if cp.Status == godo.MicroVMCheckpointStatusDeleted || cp.Status == godo.MicroVMCheckpointStatusDeleting {
		log.Printf("[WARN] MicroVM checkpoint (%s) is %s - removing from state", d.Id(), cp.Status)
		d.SetId("")
		return nil
	}

	flat, err := flattenMicroVMCheckpoint(*cp, meta, nil)
	if err != nil {
		return diag.FromErr(err)
	}
	delete(flat, "id")
	for k, v := range flat {
		if err := d.Set(k, v); err != nil {
			return diag.Errorf("error setting %s: %s", k, err)
		}
	}
	if cp.OCIRef != "" {
		src := map[string]interface{}{"oci_ref": cp.OCIRef}
		// The API never returns the credential; keep what is in state.
		if cred, ok := d.GetOk("source.0.registry_credential"); ok {
			src["registry_credential"] = cred
		}
		if err := d.Set("source", []interface{}{src}); err != nil {
			return diag.Errorf("error setting source: %s", err)
		}
	}
	return nil
}

func expandCheckpointFromImageRequest(d *schema.ResourceData) (*godo.MicroVMCheckpointFromImageCreateRequest, error) {
	req := &godo.MicroVMCheckpointFromImageCreateRequest{
		Name:   d.Get("name").(string),
		Source: &godo.MicroVMCheckpointImageSource{OCIRef: d.Get("source.0.oci_ref").(string)},
		Region: d.Get("region").(string),
		Size:   expandSizeRequest(d.Get("size")),
	}
	if req.Region == "" {
		return nil, fmt.Errorf("region is required when source is set")
	}
	if req.Size == nil {
		return nil, fmt.Errorf("size is required when source is set")
	}
	if _, ok := d.GetOk("source.0.registry_credential"); ok {
		req.Source.RegistryCredential = &godo.MicroVMRegistryCredential{
			Username: d.Get("source.0.registry_credential.0.username").(string),
			Password: d.Get("source.0.registry_credential.0.password").(string),
		}
	}
	return req, nil
}

func resourceDigitalOceanMicroVMCheckpointDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	resp, err := client.MicroVMs.DeleteCheckpoint(ctx, d.Id())
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			return nil
		}
		return diag.Errorf("Error deleting MicroVM checkpoint: %s", err)
	}

	stateConf := &retry.StateChangeConf{
		Pending: []string{
			string(godo.MicroVMCheckpointStatusAvailable),
			string(godo.MicroVMCheckpointStatusCreating),
			string(godo.MicroVMCheckpointStatusFailed),
			string(godo.MicroVMCheckpointStatusDeleting),
		},
		Target:     []string{string(godo.MicroVMCheckpointStatusDeleted)},
		Refresh:    microVMCheckpointDeleteRefreshFunc(ctx, client, d.Id()),
		Timeout:    d.Timeout(schema.TimeoutDelete),
		MinTimeout: 3 * time.Second,
	}
	if _, err := stateConf.WaitForStateContext(ctx); err != nil {
		return diag.Errorf("Error waiting for MicroVM checkpoint (%s) to be deleted: %s", d.Id(), err)
	}

	log.Printf("[INFO] MicroVM checkpoint deleted, ID: %s", d.Id())
	d.SetId("")
	return nil
}

func microVMCheckpointStatusRefreshFunc(ctx context.Context, client *godo.Client, id string) retry.StateRefreshFunc {
	return func() (interface{}, string, error) {
		cp, _, err := client.MicroVMs.GetCheckpoint(ctx, id)
		if err != nil {
			return nil, "", err
		}
		if cp.Status == godo.MicroVMCheckpointStatusFailed {
			if cp.FailureReason != "" {
				return cp, string(cp.Status), fmt.Errorf("MicroVM checkpoint %s failed: %s", id, cp.FailureReason)
			}
			return cp, string(cp.Status), fmt.Errorf("MicroVM checkpoint %s entered failed state", id)
		}
		return cp, string(cp.Status), nil
	}
}

// microVMCheckpointDeleteRefreshFunc reports a 404 as CHECKPOINT_DELETED so
// the waiter finishes whether the API hides deleted checkpoints or keeps
// returning them with that status.
func microVMCheckpointDeleteRefreshFunc(ctx context.Context, client *godo.Client, id string) retry.StateRefreshFunc {
	return func() (interface{}, string, error) {
		cp, resp, err := client.MicroVMs.GetCheckpoint(ctx, id)
		if err != nil {
			if resp != nil && resp.StatusCode == http.StatusNotFound {
				return id, string(godo.MicroVMCheckpointStatusDeleted), nil
			}
			return nil, "", err
		}
		return cp, string(cp.Status), nil
	}
}

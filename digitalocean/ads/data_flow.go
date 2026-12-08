package ads

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"time"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Data flow lifecycle states reported by the API.
const (
	dataFlowStatePending      = "pending"
	dataFlowStateProvisioning = "provisioning"
	dataFlowStateActive       = "active"
	dataFlowStatePaused       = "paused"
	dataFlowStateFailed       = "failed"
	dataFlowDesiredPaused     = "paused"
)

// Polling intervals for data flow waiters; tests shorten them.
var (
	dataFlowPollDelay    = 5 * time.Second
	dataFlowPollInterval = 3 * time.Second
)

// dataFlowComputedSchema returns the attributes the API reports on a data
// flow. The resource adds its arguments on top; the plural data source uses
// it as its record schema.
func dataFlowComputedSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"id": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "UUID of the data flow",
		},
		"name": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Name of the data flow",
		},
		"image_ref": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Container image the data flow runs",
		},
		"desired_replicas": {
			Type:        schema.TypeInt,
			Computed:    true,
			Description: "Number of replicas the data flow runs; 0 while paused",
		},
		"max_replicas": {
			Type:        schema.TypeInt,
			Computed:    true,
			Description: "Upper bound on replicas",
		},
		"state": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Lifecycle state: pending, provisioning, active, paused, failed or deleting",
		},
		"desired_state": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Target the last operation requested: running, paused, deleted or empty",
		},
		"spec": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Launch document stored by the API, as JSON",
		},
		"tarball_requested": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Digest of the function-chain tarball the manifest names",
		},
		"tarball_attached": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Digest of the function-chain tarball bound to the data flow",
		},
		"last_error": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Why the last operation stopped; empty unless set",
		},
		"created_at": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "When the data flow was created",
		},
		"updated_at": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "When the data flow was last updated",
		},
	}
}

// observedDesiredReplicas reports 0 for a paused data flow. The API keeps the
// pre-pause count, so reporting it would undo a desired_replicas = 0 config.
func observedDesiredReplicas(df *godo.ADSDataFlow) int {
	if df.State == dataFlowStatePaused || df.DesiredState == dataFlowDesiredPaused {
		return 0
	}
	return int(df.DesiredReplicas)
}

func compactJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return string(raw)
	}
	return buf.String()
}

func flattenDataFlowMap(df *godo.ADSDataFlow) map[string]interface{} {
	m := map[string]interface{}{
		"id":                df.UUID,
		"name":              df.Name,
		"image_ref":         df.ImageRef,
		"desired_replicas":  observedDesiredReplicas(df),
		"max_replicas":      int(df.MaxReplicas),
		"state":             df.State,
		"desired_state":     df.DesiredState,
		"spec":              compactJSON(df.Spec),
		"tarball_requested": "",
		"tarball_attached":  "",
		"last_error":        df.LastError,
		"created_at":        df.CreatedAt,
		"updated_at":        df.UpdatedAt,
	}
	if df.Tarball != nil {
		m["tarball_requested"] = df.Tarball.Requested
		m["tarball_attached"] = df.Tarball.Attached
	}
	return m
}

// flattenDataFlow flattens a godo.ADSDataFlow into the map shape the
// datalist datasource expects.
func flattenDataFlow(rawRecord, _ interface{}, _ map[string]interface{}) (map[string]interface{}, error) {
	df, ok := rawRecord.(godo.ADSDataFlow)
	if !ok {
		return nil, fmt.Errorf("unexpected record type %T", rawRecord)
	}
	return flattenDataFlowMap(&df), nil
}

// setDataFlowAttributes writes the observed data flow into state. The
// manifest argument is left alone: the API returns the stored launch
// document with server-written keys, not the manifest as sent.
func setDataFlowAttributes(d *schema.ResourceData, df *godo.ADSDataFlow) error {
	if df == nil {
		return fmt.Errorf("cannot set attributes from nil data flow")
	}
	d.SetId(df.UUID)
	for k, v := range flattenDataFlowMap(df) {
		if k == "id" {
			continue
		}
		if err := d.Set(k, v); err != nil {
			return fmt.Errorf("error setting %s: %w", k, err)
		}
	}
	return nil
}

// parseManifest decodes a manifest that must be a JSON object.
func parseManifest(s string) (map[string]interface{}, error) {
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil, fmt.Errorf("manifest must be a JSON object: %w", err)
	}
	if m == nil {
		return nil, fmt.Errorf("manifest must be a JSON object")
	}
	return m, nil
}

func validateManifest(v interface{}, k string) ([]string, []error) {
	if _, err := parseManifest(v.(string)); err != nil {
		return nil, []error{fmt.Errorf("%s: %w", k, err)}
	}
	return nil, nil
}

// manifestNamesTarball reports whether the manifest carries a tarball, in
// which case creation starts provisioning once the object is uploaded.
func manifestNamesTarball(m map[string]interface{}) bool {
	t, ok := m["tarball"]
	return ok && t != nil
}

// mergePatch returns the RFC 7386 merge patch that turns oldDoc into
// newDoc: removed keys become null, nested objects are diffed, and any other
// changed value is replaced whole.
func mergePatch(oldDoc, newDoc map[string]interface{}) map[string]interface{} {
	patch := map[string]interface{}{}
	for k := range oldDoc {
		if _, ok := newDoc[k]; !ok {
			patch[k] = nil
		}
	}
	for k, nv := range newDoc {
		ov, ok := oldDoc[k]
		if !ok {
			patch[k] = nv
			continue
		}
		oldObj, oldIsObj := ov.(map[string]interface{})
		newObj, newIsObj := nv.(map[string]interface{})
		if oldIsObj && newIsObj {
			if sub := mergePatch(oldObj, newObj); len(sub) > 0 {
				patch[k] = sub
			}
			continue
		}
		if !reflect.DeepEqual(ov, nv) {
			patch[k] = nv
		}
	}
	return patch
}

func isConflict(resp *godo.Response) bool {
	return resp != nil && resp.StatusCode == http.StatusConflict
}

func isNotFound(resp *godo.Response) bool {
	return resp != nil && resp.StatusCode == http.StatusNotFound
}

// retryOnConflict retries fn while the API reports another lifecycle
// operation in progress on the data flow (HTTP 409).
func retryOnConflict(ctx context.Context, timeout time.Duration, fn func() (*godo.Response, error)) error {
	return retry.RetryContext(ctx, timeout, func() *retry.RetryError {
		resp, err := fn()
		if err == nil {
			return nil
		}
		if isConflict(resp) {
			return retry.RetryableError(err)
		}
		return retry.NonRetryableError(err)
	})
}

// waitForDataFlowState polls until the data flow reaches target. `failed`
// stops the wait with the API's last_error.
func waitForDataFlowState(ctx context.Context, client *godo.Client, region, workspace, id, target string, timeout time.Duration) (*godo.ADSDataFlow, error) {
	return waitForDataFlow(ctx, client, region, workspace, id, func(df *godo.ADSDataFlow) bool {
		return df.State == target
	}, timeout)
}

// waitForDataFlow polls until ready accepts the data flow and returns that
// observation. A GET issued right after the wait can still answer with the
// earlier state, so callers record the returned data flow instead of reading
// again.
func waitForDataFlow(ctx context.Context, client *godo.Client, region, workspace, id string, ready func(*godo.ADSDataFlow) bool, timeout time.Duration) (*godo.ADSDataFlow, error) {
	conf := &retry.StateChangeConf{
		Pending: []string{"waiting"},
		Target:  []string{"ready"},
		Refresh: func() (interface{}, string, error) {
			df, _, err := client.ADS.GetDataFlow(ctx, region, workspace, id)
			if err != nil {
				return nil, "", err
			}
			if ready(df) {
				return df, "ready", nil
			}
			if df.State == dataFlowStateFailed {
				return df, df.State, fmt.Errorf("data flow %s failed: %s", id, df.LastError)
			}
			return df, "waiting", nil
		},
		Timeout:    timeout,
		Delay:      dataFlowPollDelay,
		MinTimeout: dataFlowPollInterval,
	}
	out, err := conf.WaitForStateContext(ctx)
	if err != nil {
		return nil, err
	}
	return out.(*godo.ADSDataFlow), nil
}

// waitForDataFlowGone polls until GET returns 404. Delete is asynchronous
// and the data flow reports `deleting` until teardown finishes.
func waitForDataFlowGone(ctx context.Context, client *godo.Client, region, workspace, id string, timeout time.Duration) error {
	conf := &retry.StateChangeConf{
		Pending: []string{"waiting"},
		Target:  []string{"gone"},
		Refresh: func() (interface{}, string, error) {
			df, resp, err := client.ADS.GetDataFlow(ctx, region, workspace, id)
			if err != nil {
				if isNotFound(resp) {
					return struct{}{}, "gone", nil
				}
				return nil, "", err
			}
			return df, "waiting", nil
		},
		Timeout:    timeout,
		Delay:      dataFlowPollDelay,
		MinTimeout: dataFlowPollInterval,
	}
	_, err := conf.WaitForStateContext(ctx)
	return err
}

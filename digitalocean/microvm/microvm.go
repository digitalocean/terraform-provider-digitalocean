package microvm

import (
	"context"
	"fmt"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/tag"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// stateValues is the closed set accepted by the settable `state` attribute on
// digitalocean_microvm. The API also exposes transient values (creating,
// pausing, resuming, ...) but users should never set those directly.
var stateValues = []string{
	string(godo.MicroVMStateRunning),
	string(godo.MicroVMStatePaused),
}

// networkingValues enumerates the accepted values for the `networking`
// attribute on digitalocean_microvm.
var networkingValues = []string{
	string(godo.MicroVMNetworkingPublic),
	string(godo.MicroVMNetworkingVPC),
}

// egressActionValues enumerates the accepted egress_policy.default_action values.
var egressActionValues = []string{
	string(godo.MicroVMEgressActionDeny),
	string(godo.MicroVMEgressActionAllow),
}

// validateEgressDomain rejects values the platform cannot match: rules match
// the host only, so paths, CIDR ranges and ports are not valid.
func validateEgressDomain(v interface{}, k string) (ws []string, errs []error) {
	s, _ := v.(string)
	if s == "" || strings.ContainsAny(s, "/: \t") {
		errs = append(errs, fmt.Errorf("%q must be a bare host such as api.example.com or *.example.com (no scheme, path, port or CIDR), got %q", k, s))
	}
	return
}

// httpProtocolValues enumerates the accepted values for the `http_protocol`
// attribute on digitalocean_microvm. The control plane accepts only
// `http` (HTTP/1.1) and `http2`; `https` is not a valid platform value.
var httpProtocolValues = []string{
	string(godo.MicroVMHTTPProtocolHTTP),
	string(godo.MicroVMHTTPProtocolHTTP2),
}

// microVMResourceSchema returns the resource-side schema used by
// ResourceDigitalOceanMicroVM. The data source schemas reuse this via
// microVMDataSourceSchema which recasts everything to Computed.
func microVMResourceSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"name": {
			Type:         schema.TypeString,
			Required:     true,
			Description:  "Name of the MicroVM",
			ValidateFunc: validation.NoZeroValues,
		},
		"region": {
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ForceNew:     true,
			Description:  "DigitalOcean region slug. Required when creating from oci_ref; optional when restoring from a checkpoint (inherited).",
			ValidateFunc: validation.NoZeroValues,
		},
		"size": {
			Type:        schema.TypeList,
			Optional:    true,
			Computed:    true,
			ForceNew:    true,
			MaxItems:    1,
			Description: "Compute size. Required when creating from oci_ref; optional when restoring from a checkpoint (inherited).",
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
						Description: "Attached disk in GB (provisioned with the size)",
					},
				},
			},
		},
		"source": {
			Type:        schema.TypeList,
			Required:    true,
			ForceNew:    true,
			MaxItems:    1,
			Description: "Workload source. Exactly one of oci_ref or checkpoint_id must be set.",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"oci_ref": {
						Type:         schema.TypeString,
						Optional:     true,
						ForceNew:     true,
						Description:  "OCI reference for the workload container",
						ValidateFunc: validation.NoZeroValues,
					},
					"checkpoint_id": {
						Type:         schema.TypeString,
						Optional:     true,
						ForceNew:     true,
						Description:  "Checkpoint UUID to restore",
						ValidateFunc: validation.NoZeroValues,
					},
				},
			},
		},
		"networking": {
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ForceNew:     true,
			Description:  "Networking mode: 'public' or 'vpc'",
			ValidateFunc: validation.StringInSlice(networkingValues, false),
		},
		"vpc_uuid": {
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ForceNew:     true,
			Description:  "UUID of the VPC to attach the MicroVM to. Only valid when networking is 'vpc'.",
			ValidateFunc: validation.NoZeroValues,
		},
		"http_port": {
			Type:         schema.TypeInt,
			Optional:     true,
			ForceNew:     true,
			Description:  "Port the MicroVM exposes over HTTP",
			ValidateFunc: validation.IntBetween(1, 65535),
		},
		"http_protocol": {
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ForceNew:     true,
			Description:  "HTTP protocol: 'http' or 'http2'",
			ValidateFunc: validation.StringInSlice(httpProtocolValues, false),
		},
		"ports": {
			Type:        schema.TypeSet,
			Optional:    true,
			Computed:    true,
			ForceNew:    true,
			Description: "Guest ports open for ingress. Defaults to just http_port when omitted.",
			Elem: &schema.Schema{
				Type:         schema.TypeInt,
				ValidateFunc: validation.IntBetween(1, 65535),
			},
		},
		"environment": {
			Type:        schema.TypeMap,
			Optional:    true,
			ForceNew:    true,
			Description: "Environment variables passed to the MicroVM",
			Elem:        &schema.Schema{Type: schema.TypeString},
		},
		"auto_pause": {
			Type:        schema.TypeList,
			Optional:    true,
			Computed:    true,
			MaxItems:    1,
			Description: "Auto-pause configuration. idle_timeout updates in place; changing enabled forces recreation.",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"enabled": {
						Type:        schema.TypeBool,
						Required:    true,
						ForceNew:    true,
						Description: "Whether auto-pause is enabled. Forces recreation on change (no in-place API path).",
					},
					"idle_timeout": {
						Type:         schema.TypeString,
						Optional:     true,
						Computed:     true,
						Description:  "Idle timeout as a Go duration string (e.g. '5m', '30s'). Updates in place.",
						ValidateFunc: validation.NoZeroValues,
					},
				},
			},
		},
		"auto_resume": {
			Type:        schema.TypeBool,
			Optional:    true,
			Computed:    true,
			ForceNew:    true,
			Description: "Whether the MicroVM should auto-resume on request. Forces recreation on change: the MicroVMs API has no in-place update path for auto_resume.",
		},
		"privileged": {
			Type:        schema.TypeBool,
			Optional:    true,
			Computed:    true,
			ForceNew:    true,
			Description: "Whether the workload runs under the privileged profile, which an image that runs its own container engine (Docker) needs. When omitted, the team's default applies: privileged when Docker workloads are enabled for the team. Set to false to create an unprivileged MicroVM on such a team. Only valid with source.oci_ref. This is a create-time option, so a change forces recreation.",
		},
		"ingress_enabled": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     true,
			ForceNew:    true,
			Description: "Whether the MicroVM is created with a default public ingress URL. Defaults to true. Set to false to create the MicroVM without a default URL; additional URLs can be added later with the digitalocean_microvm_ingress resource. This is a create-time option, so a change forces recreation.",
		},
		"tags": tag.TagsSchema(),
		"egress_policy": {
			Type:        schema.TypeList,
			Optional:    true,
			Computed:    true,
			ForceNew:    true,
			MaxItems:    1,
			Description: "Outbound allow list for the MicroVM. Omit for unrestricted egress. Public networking only; fixed at create, so a change forces recreation. With a policy set, only HTTP and HTTPS through the platform proxy to allowed destinations works. A MicroVM restored from a checkpoint inherits the origin's policy.",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"default_action": {
						Type:         schema.TypeString,
						Optional:     true,
						Computed:     true,
						ForceNew:     true,
						Description:  "What to do with a destination no rule matches: 'deny' or 'allow'. Defaults to 'deny'.",
						ValidateFunc: validation.StringInSlice(egressActionValues, false),
					},
					"rule": {
						Type:        schema.TypeList,
						Optional:    true,
						ForceNew:    true,
						MaxItems:    50,
						Description: "An allowed destination. Set exactly one of domain or ip.",
						Elem: &schema.Resource{
							Schema: map[string]*schema.Schema{
								"domain": {
									Type:         schema.TypeString,
									Optional:     true,
									ForceNew:     true,
									Description:  "An exact host such as 'api.example.com', or a wildcard such as '*.example.com'.",
									ValidateFunc: validateEgressDomain,
								},
								"ip": {
									Type:         schema.TypeString,
									Optional:     true,
									ForceNew:     true,
									Description:  "An exact IP address. CIDR ranges are not supported.",
									ValidateFunc: validation.IsIPAddress,
								},
							},
						},
					},
				},
			},
		},
		"state": {
			Type:             schema.TypeString,
			Optional:         true,
			Default:          string(godo.MicroVMStateRunning),
			Description:      "Desired lifecycle state: 'running' or 'paused'. Changes are applied by calling the microvm pause / resume action endpoints.",
			ValidateFunc:     validation.StringInSlice(stateValues, false),
			DiffSuppressFunc: suppressStateDiffWhenAutoPause,
		},
		"current_state": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Observed lifecycle state of the MicroVM",
		},
		"failure_reason": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Human-readable explanation when current_state is failed",
		},
		"urls": {
			Type:        schema.TypeList,
			Computed:    true,
			Description: "Ingress URLs for the MicroVM",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"id": {
						Type:        schema.TypeString,
						Computed:    true,
						Description: "Stable identifier of the URL",
					},
					"hostname": {
						Type:        schema.TypeString,
						Computed:    true,
						Description: "Hostname (no scheme)",
					},
					"port": {
						Type:        schema.TypeInt,
						Computed:    true,
						Description: "Guest port this URL forwards to",
					},
					"default": {
						Type:        schema.TypeBool,
						Computed:    true,
						Description: "Whether this is the system default URL",
					},
					"status": {
						Type:        schema.TypeString,
						Computed:    true,
						Description: "URL lifecycle status (PENDING or ACTIVE)",
					},
				},
			},
		},
		"created_at": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "The creation timestamp for the MicroVM",
		},
		"urn": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "The uniform resource name (URN) for the MicroVM",
		},
	}
}

// microVMDataSourceSchema returns the resource schema recast so every
// attribute is Computed and safe to expose on the datasource. Filter/select
// attributes (id, name) are re-set to Optional+Computed by the caller.
func microVMDataSourceSchema() map[string]*schema.Schema {
	base := microVMResourceSchema()
	for k, v := range base {
		clone := *v
		clone.Required = false
		clone.Optional = false
		clone.ForceNew = false
		clone.Default = nil
		clone.ValidateFunc = nil
		clone.DiffSuppressFunc = nil
		clone.ConflictsWith = nil
		clone.Computed = true
		clone.MaxItems = 0
		clone.MinItems = 0
		base[k] = &clone
	}
	base["id"] = &schema.Schema{
		Type:        schema.TypeString,
		Computed:    true,
		Description: "MicroVM ID",
	}
	return base
}

// suppressStateDiffWhenAutoPause suppresses spurious `state` diffs when
// auto_pause is enabled: the API can flip the observed state to `paused` at
// any time, and Terraform should not fight the platform in that case. The
// diff is only suppressed when moving from `paused` (observed) to `running`
// (config) — the reverse (user explicitly requesting `paused`) always applies.
func suppressStateDiffWhenAutoPause(_, oldValue, newValue string, d *schema.ResourceData) bool {
	if !autoPauseEnabled(d) {
		return false
	}
	return oldValue == string(godo.MicroVMStatePaused) &&
		newValue == string(godo.MicroVMStateRunning)
}

// autoPauseEnabled returns true when the resource config declares an
// `auto_pause` block with `enabled = true`.
func autoPauseEnabled(d *schema.ResourceData) bool {
	raw, ok := d.GetOk("auto_pause")
	if !ok {
		return false
	}
	list, ok := raw.([]interface{})
	if !ok || len(list) == 0 || list[0] == nil {
		return false
	}
	entry, ok := list[0].(map[string]interface{})
	if !ok {
		return false
	}
	enabled, _ := entry["enabled"].(bool)
	return enabled
}

// expandAutoPause turns the `auto_pause` HCL block into a godo AutoPauseConfig.
// Returns nil when the block is empty.
func expandAutoPause(raw interface{}) *godo.AutoPauseConfig {
	list, ok := raw.([]interface{})
	if !ok || len(list) == 0 || list[0] == nil {
		return nil
	}
	entry, ok := list[0].(map[string]interface{})
	if !ok {
		return nil
	}
	cfg := &godo.AutoPauseConfig{}
	if v, ok := entry["enabled"].(bool); ok {
		cfg.Enabled = godo.PtrTo(v)
	}
	if v, ok := entry["idle_timeout"].(string); ok && v != "" {
		cfg.IdleTimeout = v
	}
	return cfg
}

// expandMicroVMUpdateRequest builds a PATCH body from the changed name, tags,
// and auto_pause.idle_timeout. Returns nil when none of them changed. The API
// accepts only idle_timeout inside auto_pause, so enabled is never sent.
func expandMicroVMUpdateRequest(d *schema.ResourceData) *godo.MicroVMUpdateRequest {
	req := &godo.MicroVMUpdateRequest{}
	changed := false
	if d.HasChange("name") {
		req.Name = d.Get("name").(string)
		changed = true
	}
	if d.HasChange("tags") {
		tags := tag.ExpandTags(d.Get("tags").(*schema.Set).List())
		if tags == nil {
			tags = []string{}
		}
		req.Tags = &tags
		changed = true
	}
	if d.HasChange("auto_pause.0.idle_timeout") {
		if v, ok := d.Get("auto_pause.0.idle_timeout").(string); ok && v != "" {
			req.AutoPause = &godo.AutoPauseConfig{IdleTimeout: v}
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return req
}

// flattenAutoPause converts a godo AutoPauseConfig back into the list-of-map
// shape that Terraform expects for a single-item block.
func flattenAutoPause(cfg *godo.AutoPauseConfig) []interface{} {
	if cfg == nil {
		return nil
	}
	entry := map[string]interface{}{}
	if cfg.Enabled != nil {
		entry["enabled"] = *cfg.Enabled
	} else {
		entry["enabled"] = false
	}
	entry["idle_timeout"] = cfg.IdleTimeout
	return []interface{}{entry}
}

// expandEgressPolicy turns the `egress_policy` block into a godo policy.
// Returns nil when the block is absent, which leaves egress unrestricted.
func expandEgressPolicy(raw interface{}) (*godo.MicroVMEgressPolicy, error) {
	list, ok := raw.([]interface{})
	if !ok || len(list) == 0 || list[0] == nil {
		return nil, nil
	}
	entry, ok := list[0].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid egress_policy block")
	}

	policy := &godo.MicroVMEgressPolicy{}
	if v, ok := entry["default_action"].(string); ok && v != "" {
		policy.DefaultAction = godo.MicroVMEgressAction(v)
	}
	rules, _ := entry["rule"].([]interface{})
	for i, r := range rules {
		rule, _ := r.(map[string]interface{})
		domain, _ := rule["domain"].(string)
		ip, _ := rule["ip"].(string)
		if (domain == "") == (ip == "") {
			return nil, fmt.Errorf("egress_policy.rule.%d must set exactly one of domain or ip", i)
		}
		policy.Rules = append(policy.Rules, godo.MicroVMEgressRule{Domain: domain, IP: ip})
	}
	return policy, nil
}

func flattenEgressPolicy(policy *godo.MicroVMEgressPolicy) []interface{} {
	if policy == nil {
		return nil
	}
	rules := make([]interface{}, len(policy.Rules))
	for i, r := range policy.Rules {
		rules[i] = map[string]interface{}{"domain": r.Domain, "ip": r.IP}
	}
	return []interface{}{map[string]interface{}{
		"default_action": string(policy.DefaultAction),
		"rule":           rules,
	}}
}

// expandEnvironment converts the `environment` map[string]interface{} that
// Terraform produces into the map[string]string that godo expects.
func expandEnvironment(raw interface{}) map[string]string {
	m, ok := raw.(map[string]interface{})
	if !ok || len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

func expandSource(raw interface{}) (*godo.MicroVMSource, error) {
	list, ok := raw.([]interface{})
	if !ok || len(list) == 0 || list[0] == nil {
		return nil, fmt.Errorf("source is required")
	}
	entry, ok := list[0].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid source block")
	}
	ociRef, _ := entry["oci_ref"].(string)
	checkpointID, _ := entry["checkpoint_id"].(string)
	if (ociRef == "") == (checkpointID == "") {
		return nil, fmt.Errorf("source must set exactly one of oci_ref or checkpoint_id")
	}
	src := &godo.MicroVMSource{}
	if ociRef != "" {
		src.OCIRef = ociRef
	} else {
		src.CheckpointID = checkpointID
	}
	return src, nil
}

func flattenSource(src *godo.MicroVMSource) []interface{} {
	if src == nil {
		return nil
	}
	entry := map[string]interface{}{}
	if src.OCIRef != "" {
		entry["oci_ref"] = src.OCIRef
	}
	if src.CheckpointID != "" {
		entry["checkpoint_id"] = src.CheckpointID
	}
	return []interface{}{entry}
}

func expandSizeRequest(raw interface{}) *godo.MicroVMSizeRequest {
	list, ok := raw.([]interface{})
	if !ok || len(list) == 0 || list[0] == nil {
		return nil
	}
	entry, ok := list[0].(map[string]interface{})
	if !ok {
		return nil
	}
	return &godo.MicroVMSizeRequest{
		CPU:    uint32(entry["cpu"].(int)),
		Memory: uint32(entry["memory"].(int)),
	}
}

func flattenSize(size *godo.MicroVMSize) []interface{} {
	if size == nil {
		return nil
	}
	return []interface{}{map[string]interface{}{
		"cpu":    int(size.CPU),
		"memory": int(size.Memory),
		"disk":   int(size.Disk),
	}}
}

func expandPorts(raw interface{}) []uint32 {
	set, ok := raw.(*schema.Set)
	if !ok || set == nil || set.Len() == 0 {
		return nil
	}
	ports := make([]uint32, 0, set.Len())
	for _, v := range set.List() {
		ports = append(ports, uint32(v.(int)))
	}
	return ports
}

func flattenPorts(ports []uint32) *schema.Set {
	vals := make([]interface{}, len(ports))
	for i, p := range ports {
		vals[i] = int(p)
	}
	return schema.NewSet(schema.HashInt, vals)
}

func flattenURLs(urls []godo.MicroVMURL) []interface{} {
	out := make([]interface{}, len(urls))
	for i, u := range urls {
		out[i] = map[string]interface{}{
			"id":       u.ID,
			"hostname": u.Hostname,
			"port":     u.Port,
			"default":  u.Default,
			"status":   string(u.Status),
		}
	}
	return out
}

// setMicroVMAttributes writes the state observed on a godo.MicroVM
// into the ResourceData without touching the settable `state` attribute
// (which reflects user intent, not observed state).
func setMicroVMAttributes(d *schema.ResourceData, m *godo.MicroVM) error {
	if m == nil {
		return fmt.Errorf("cannot set attributes from nil MicroVM")
	}
	d.SetId(m.ID)
	d.Set("name", m.Name)
	d.Set("region", m.Region)
	d.Set("networking", string(m.Networking))
	d.Set("http_protocol", string(m.HTTPProtocol))
	d.Set("current_state", string(m.State))
	d.Set("failure_reason", m.FailureReason)
	d.Set("created_at", m.Created)
	d.Set("urn", m.URN())

	if err := d.Set("size", flattenSize(m.Size)); err != nil {
		return fmt.Errorf("error setting size: %w", err)
	}
	if err := d.Set("source", flattenSource(m.Source)); err != nil {
		return fmt.Errorf("error setting source: %w", err)
	}
	if err := d.Set("urls", flattenURLs(m.URLs)); err != nil {
		return fmt.Errorf("error setting urls: %w", err)
	}
	if err := d.Set("ports", flattenPorts(m.Ports)); err != nil {
		return fmt.Errorf("error setting ports: %w", err)
	}
	if err := d.Set("auto_pause", flattenAutoPause(m.AutoPause)); err != nil {
		return fmt.Errorf("error setting auto_pause: %w", err)
	}
	if m.AutoResume != nil {
		d.Set("auto_resume", *m.AutoResume)
	}
	d.Set("privileged", m.Privileged)
	if err := d.Set("tags", tag.FlattenTags(m.Tags)); err != nil {
		return fmt.Errorf("error setting tags: %w", err)
	}
	if err := d.Set("egress_policy", flattenEgressPolicy(m.EgressPolicy)); err != nil {
		return fmt.Errorf("error setting egress_policy: %w", err)
	}
	return nil
}

// expandPrivileged reads `privileged` from the raw config, so that an unset
// attribute stays nil (the team's default) and an explicit false is sent.
// d.Get cannot tell the two apart.
func expandPrivileged(rawConfig cty.Value) *bool {
	if rawConfig.IsNull() || !rawConfig.IsKnown() || !rawConfig.Type().IsObjectType() || !rawConfig.Type().HasAttribute("privileged") {
		return nil
	}
	v := rawConfig.GetAttr("privileged")
	if v.IsNull() || !v.IsKnown() {
		return nil
	}
	return godo.PtrTo(v.True())
}

// flattenMicroVM flattens a godo.MicroVM into the map shape the
// datalist datasource expects.
func flattenMicroVM(rawRecord, _ interface{}, _ map[string]interface{}) (map[string]interface{}, error) {
	m, ok := rawRecord.(godo.MicroVM)
	if !ok {
		return nil, fmt.Errorf("unexpected record type %T", rawRecord)
	}
	out := map[string]interface{}{
		"id":             m.ID,
		"name":           m.Name,
		"region":         m.Region,
		"size":           flattenSize(m.Size),
		"source":         flattenSource(m.Source),
		"networking":     string(m.Networking),
		"http_protocol":  string(m.HTTPProtocol),
		"urls":           flattenURLs(m.URLs),
		"ports":          flattenPorts(m.Ports),
		"failure_reason": m.FailureReason,
		"current_state":  string(m.State),
		"state":          string(m.State),
		"created_at":     m.Created,
		"urn":            m.URN(),
		"auto_pause":     flattenAutoPause(m.AutoPause),
		"tags":           tag.FlattenTags(m.Tags),
		"egress_policy":  flattenEgressPolicy(m.EgressPolicy),
		"privileged":     m.Privileged,
	}
	if m.AutoResume != nil {
		out["auto_resume"] = *m.AutoResume
	} else {
		out["auto_resume"] = false
	}
	return out, nil
}

// getDigitalOceanMicroVMs is the GetRecords callback for the plural
// MicroVM datasource. The optional region, name, and tag_name filters are
// applied server-side and combine with logical AND.
func getDigitalOceanMicroVMs(meta interface{}, extra map[string]interface{}) ([]interface{}, error) {
	client := meta.(*config.CombinedConfig).GodoClient()

	opts := &godo.ListMicroVMsOptions{
		ListOptions: godo.ListOptions{Page: 1, PerPage: 200},
	}
	opts.Region, _ = extra["region"].(string)
	opts.Name, _ = extra["name"].(string)
	opts.TagName, _ = extra["tag_name"].(string)

	var records []interface{}
	for {
		batch, resp, err := client.MicroVMs.ListFiltered(context.Background(), opts)
		if err != nil {
			return nil, fmt.Errorf("error retrieving MicroVMs: %w", err)
		}
		for _, m := range batch {
			records = append(records, m)
		}
		if resp == nil || resp.Links == nil || resp.Links.IsLastPage() {
			break
		}
		page, err := resp.Links.CurrentPage()
		if err != nil {
			return nil, fmt.Errorf("error paging MicroVMs: %w", err)
		}
		opts.Page = page + 1
	}
	return records, nil
}

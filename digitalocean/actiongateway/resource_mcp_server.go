package actiongateway

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/customdiff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const (
	mcpCredentialSourceNone       = "none"
	mcpCredentialSourceSecret     = "secret"
	mcpCredentialSourceConnection = "connection"

	mcpSyncStatusPending = "pending"
)

var errEnabledToolsRequireSyncUser = fmt.Errorf("enabled_tools requires sync_user_id when credential_ref_source is %q: the server's tools are discovered and verified as that user", mcpCredentialSourceConnection)

// mcpOAuthArguments lists, for each OAuth argument a connection requires, the
// arguments that can supply it.
var mcpOAuthArguments = [][]string{
	{"oauth_client_id"},
	{"oauth_client_secret", "oauth_client_secret_wo"},
	{"oauth_authorize_url"},
	{"oauth_token_url"},
	{"oauth_scopes"},
}

// ResourceDigitalOceanActionGatewayMCPServer returns the
// digitalocean_action_gateway_mcp_server resource. Only the description and
// the enabled tools can change in place; the endpoint and credentials cannot
// be changed without registering the server again.
func ResourceDigitalOceanActionGatewayMCPServer() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceDigitalOceanActionGatewayMCPServerCreate,
		ReadContext:   resourceDigitalOceanActionGatewayMCPServerRead,
		UpdateContext: resourceDigitalOceanActionGatewayMCPServerUpdate,
		DeleteContext: resourceDigitalOceanActionGatewayMCPServerDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(5 * time.Minute),
			Update: schema.DefaultTimeout(5 * time.Minute),
		},
		CustomizeDiff: customdiff.All(
			validateMCPServerCredentials,
			customdiff.ComputedIf("discovered_tools", rediscoversTools),
			customdiff.ComputedIf("tool_count", rediscoversTools),
			customdiff.ComputedIf("sync_status", rediscoversTools),
			customdiff.ComputedIf("sync_error", rediscoversTools),
			customdiff.ComputedIf("last_synced_at", rediscoversTools),
			customdiff.ComputedIf("protocol_version", rediscoversTools),
			customdiff.ComputedIf("updated_at", rediscoversTools),
			customdiff.ComputedIf("enabled_tools", rediscoversUnmanagedTools),
		),
		Schema: map[string]*schema.Schema{
			"server_ref": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "Identifier for the server, unique within your team. Prefixes the slugs of the server's tools.",
				ValidateFunc: validation.StringMatch(serverRefRegexp, "must start with a lowercase letter and contain at most 64 characters from [a-z0-9-]"),
			},
			"endpoint": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "HTTPS URL of the server's MCP endpoint",
				ValidateFunc: validation.IsURLWithHTTPS,
			},
			"transport": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				Description:  "MCP transport. Only streamable_http is supported.",
				ValidateFunc: validation.StringInSlice([]string{"streamable_http"}, false),
			},
			"credential_ref_source": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				Description:  "How requests to the server authenticate: none (the default), secret, or connection",
				ValidateFunc: validation.StringInSlice([]string{mcpCredentialSourceNone, mcpCredentialSourceSecret, mcpCredentialSourceConnection}, false),
			},
			"credential_ref": {
				Type:          schema.TypeString,
				Optional:      true,
				Computed:      true,
				ForceNew:      true,
				Description:   "For credential_ref_source secret: reference to a secret your team stores with DigitalOcean",
				ConflictsWith: []string{"api_key", "api_key_wo"},
				ValidateFunc:  validation.NoZeroValues,
			},
			"api_key": {
				Type:          schema.TypeString,
				Optional:      true,
				Sensitive:     true,
				ForceNew:      true,
				Description:   "For credential_ref_source secret: the key or token sent to the server. The API never returns it, but it is stored in state; use api_key_wo to avoid that.",
				ConflictsWith: []string{"credential_ref", "api_key_wo"},
				ValidateFunc:  validation.NoZeroValues,
			},
			"api_key_wo": {
				Type:          schema.TypeString,
				Optional:      true,
				Sensitive:     true,
				WriteOnly:     true,
				Description:   "For credential_ref_source secret: the key or token sent to the server, as a write-only argument that is never stored in state. Requires Terraform 1.11 or later.",
				ConflictsWith: []string{"credential_ref", "api_key"},
				RequiredWith:  []string{"api_key_wo_version"},
				ValidateFunc:  validation.NoZeroValues,
			},
			"api_key_wo_version": {
				Type:         schema.TypeInt,
				Optional:     true,
				ForceNew:     true,
				Description:  "Version of api_key_wo. Changing it registers the server again with the new key.",
				RequiredWith: []string{"api_key_wo"},
			},
			"oauth_client_id": {
				Type:         schema.TypeString,
				Optional:     true,
				ForceNew:     true,
				Description:  "For credential_ref_source connection: client ID of your team's OAuth client for the server",
				ValidateFunc: validation.NoZeroValues,
			},
			"oauth_client_secret": {
				Type:          schema.TypeString,
				Optional:      true,
				Sensitive:     true,
				ForceNew:      true,
				Description:   "For credential_ref_source connection: client secret of your team's OAuth client. The API never returns it, but it is stored in state; use oauth_client_secret_wo to avoid that.",
				ConflictsWith: []string{"oauth_client_secret_wo"},
				ValidateFunc:  validation.NoZeroValues,
			},
			"oauth_client_secret_wo": {
				Type:          schema.TypeString,
				Optional:      true,
				Sensitive:     true,
				WriteOnly:     true,
				Description:   "For credential_ref_source connection: client secret of your team's OAuth client, as a write-only argument that is never stored in state. Requires Terraform 1.11 or later.",
				ConflictsWith: []string{"oauth_client_secret"},
				RequiredWith:  []string{"oauth_client_secret_wo_version"},
				ValidateFunc:  validation.NoZeroValues,
			},
			"oauth_client_secret_wo_version": {
				Type:         schema.TypeInt,
				Optional:     true,
				ForceNew:     true,
				Description:  "Version of oauth_client_secret_wo. Changing it registers the server again with the new secret.",
				RequiredWith: []string{"oauth_client_secret_wo"},
			},
			"oauth_authorize_url": {
				Type:         schema.TypeString,
				Optional:     true,
				ForceNew:     true,
				Description:  "For credential_ref_source connection: the OAuth authorization endpoint",
				ValidateFunc: validation.IsURLWithHTTPS,
			},
			"oauth_token_url": {
				Type:         schema.TypeString,
				Optional:     true,
				ForceNew:     true,
				Description:  "For credential_ref_source connection: the OAuth token endpoint",
				ValidateFunc: validation.IsURLWithHTTPS,
			},
			"oauth_scopes": {
				Type:        schema.TypeSet,
				Optional:    true,
				ForceNew:    true,
				MaxItems:    64,
				Description: "For credential_ref_source connection: the scopes to request from each user",
				Elem:        &schema.Schema{Type: schema.TypeString},
			},
			"oauth_authorization_ttl_seconds": {
				Type:         schema.TypeInt,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				Description:  "How long, in seconds, a user's authorization may be reused before they must consent again. 0 means 30 days.",
				ValidateFunc: validation.IntAtLeast(0),
			},
			"description": {
				Type:         schema.TypeString,
				Optional:     true,
				Description:  "Description shown on the server's catalog card",
				ValidateFunc: validation.StringLenBetween(0, 1024),
			},
			"enabled_tools": {
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Description: "Slugs of the discovered tools to enable, such as <server_ref>_<tool>. Every other tool of the server is disabled.",
				Elem:        &schema.Schema{Type: schema.TypeString},
			},
			"sync_user_id": {
				Type:         schema.TypeString,
				Optional:     true,
				Description:  "For credential_ref_source connection: the user whose authorization is used to discover and verify the server's tools. Adding or changing it discovers the tools again.",
				ValidateFunc: validateUserID,
			},
			"sync_status": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Status of the most recent tool discovery",
			},
			"sync_error": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Error from the most recent tool discovery, if any",
			},
			"last_synced_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "When the server's tools were last discovered",
			},
			"protocol_version": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "MCP protocol version the server reported",
			},
			"tool_count": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Number of tools discovered on the server",
			},
			"discovered_tools": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "Tools discovered on the server",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"name": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"tool_slug": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"description": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"enabled": {
							Type:     schema.TypeBool,
							Computed: true,
						},
						"quarantined": {
							Type:     schema.TypeBool,
							Computed: true,
						},
						"quarantine_reason": {
							Type:     schema.TypeString,
							Computed: true,
						},
					},
				},
			},
			"created_at": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"updated_at": {
				Type:     schema.TypeString,
				Computed: true,
			},
		},
	}
}

// rediscoversTools reports whether an update discovers the server's tools
// again: when enabled_tools changes, or when sync_user_id is set to another
// user.
func rediscoversTools(_ context.Context, d *schema.ResourceDiff, _ interface{}) bool {
	if d.Id() == "" {
		return false
	}
	syncUserSet := d.HasChange("sync_user_id") && (!d.NewValueKnown("sync_user_id") || d.Get("sync_user_id").(string) != "")
	return d.HasChange("enabled_tools") || syncUserSet
}

// rediscoversUnmanagedTools reports whether a rediscovery may change the
// enabled tools of a server whose configuration leaves them unmanaged.
func rediscoversUnmanagedTools(ctx context.Context, d *schema.ResourceDiff, meta interface{}) bool {
	managed, known := enabledToolsManaged(d.GetRawConfig())
	return known && !managed && rediscoversTools(ctx, d, meta)
}

// enabledToolsManaged reports whether the configuration lists the tools to
// enable. An omitted or empty enabled_tools leaves the server's enabled tools
// as they are. known is false when no configuration is available.
func enabledToolsManaged(raw cty.Value) (managed, known bool) {
	if raw.IsNull() || !raw.IsKnown() {
		return false, false
	}
	v := raw.GetAttr("enabled_tools")
	if !v.IsWhollyKnown() {
		return true, true
	}
	return isConfigured(v), true
}

func validateMCPServerCredentials(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	return validateMCPServerCredentialConfig(d.GetRawConfig())
}

// validateMCPServerCredentialConfig checks that the arguments a credential
// source needs are configured. Values unknown until apply are not checked.
func validateMCPServerCredentialConfig(raw cty.Value) error {
	if raw.IsNull() || !raw.IsKnown() {
		return nil
	}

	source := raw.GetAttr("credential_ref_source")
	if !source.IsWhollyKnown() {
		return nil
	}
	sourceValue := mcpCredentialSourceNone
	if !source.IsNull() {
		sourceValue = source.AsString()
	}

	switch sourceValue {
	case mcpCredentialSourceSecret:
		if !satisfiesRequirement(raw, []string{"credential_ref", "api_key", "api_key_wo"}) {
			return fmt.Errorf("credential_ref_source %q requires one of credential_ref, api_key, or api_key_wo", sourceValue)
		}
	case mcpCredentialSourceConnection:
		for _, keys := range mcpOAuthArguments {
			if !satisfiesRequirement(raw, keys) {
				return fmt.Errorf("credential_ref_source %q requires %s", sourceValue, strings.Join(keys, " or "))
			}
		}
		syncUser, tools := raw.GetAttr("sync_user_id"), raw.GetAttr("enabled_tools")
		listsTools := tools.IsKnown() && !tools.IsNull() && (!tools.IsWhollyKnown() || isConfigured(tools))
		if syncUser.IsWhollyKnown() && !isConfigured(syncUser) && listsTools {
			return errEnabledToolsRequireSyncUser
		}
	}
	return nil
}

// canDiscoverMCPServerTools reports whether the server's tools can be
// discovered. Those of a server registered with credential_ref_source
// connection can be discovered only as sync_user_id.
func canDiscoverMCPServerTools(d *schema.ResourceData) bool {
	return d.Get("credential_ref_source").(string) != mcpCredentialSourceConnection || d.Get("sync_user_id").(string) != ""
}

func isConfigured(v cty.Value) bool {
	if v.IsNull() {
		return false
	}
	if v.Type() == cty.String {
		return v.AsString() != ""
	}
	if v.Type().IsSetType() || v.Type().IsListType() {
		return v.LengthInt() > 0
	}
	return true
}

func resourceDigitalOceanActionGatewayMCPServerCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	enabledTools, manageTools := d.GetOk("enabled_tools")
	if manageTools && !canDiscoverMCPServerTools(d) {
		return diag.FromErr(errEnabledToolsRequireSyncUser)
	}

	req := &godo.ActionGatewayMCPServerCreateRequest{
		ServerRef:           d.Get("server_ref").(string),
		Endpoint:            d.Get("endpoint").(string),
		Transport:           d.Get("transport").(string),
		CredentialRefSource: d.Get("credential_ref_source").(string),
		CredentialRef:       d.Get("credential_ref").(string),
		APIKey:              configuredSecret(d, "api_key"),
		Description:         d.Get("description").(string),
		OAuthClientID:       d.Get("oauth_client_id").(string),
		OAuthClientSecret:   configuredSecret(d, "oauth_client_secret"),
		OAuthAuthorizeURL:   d.Get("oauth_authorize_url").(string),
		OAuthTokenURL:       d.Get("oauth_token_url").(string),
		OAuthScopes:         expandStringSet(d.Get("oauth_scopes")),
	}
	if v, ok := d.GetOk("oauth_authorization_ttl_seconds"); ok {
		req.OAuthAuthorizationTTLSeconds = strconv.Itoa(v.(int))
	}

	created, _, err := client.ActionGateway.MCPServers.Create(ctx, req)
	if err != nil {
		return diag.Errorf("Error registering Action Gateway MCP server: %s", err)
	}
	if created.MCPServer == nil || created.MCPServer.ServerRef == "" {
		return diag.Errorf("Error registering Action Gateway MCP server: response contained no server")
	}

	d.SetId(created.MCPServer.ServerRef)
	log.Printf("[INFO] Action Gateway MCP server registered: %s", d.Id())

	if !canDiscoverMCPServerTools(d) {
		return resourceDigitalOceanActionGatewayMCPServerRead(ctx, d, meta)
	}

	// A discovery that cannot complete yet, such as one waiting on a user's
	// authorization, is reported as a warning rather than an error so the
	// server is not tainted. Read leaves enabled_tools empty, and the next
	// apply discovers and enables the tools again.
	var diags diag.Diagnostics
	syncUserID := d.Get("sync_user_id").(string)
	discoverCtx, cancel := discoveryContext(ctx, d.Timeout(schema.TimeoutCreate))
	defer cancel()
	if err := discoverMCPServerTools(discoverCtx, client, d.Id(), syncUserID); err != nil {
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "Action Gateway MCP server tools were not discovered",
			Detail:   err.Error(),
		})
	} else if manageTools {
		if err := setMCPServerEnabledTools(ctx, client, d.Id(), expandStringSet(enabledTools), syncUserID); err != nil {
			return append(diags, diag.FromErr(err)...)
		}
	}

	return append(diags, resourceDigitalOceanActionGatewayMCPServerRead(ctx, d, meta)...)
}

func resourceDigitalOceanActionGatewayMCPServerRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	found, resp, err := client.ActionGateway.MCPServers.Get(ctx, d.Id())
	if err != nil {
		if isNotFound(resp) {
			log.Printf("[WARN] Action Gateway MCP server (%s) not found - removing from state", d.Id())
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error retrieving Action Gateway MCP server: %s", err)
	}
	if found.MCPServer == nil {
		d.SetId("")
		return nil
	}

	tools, _, err := client.ActionGateway.MCPServers.ListTools(ctx, d.Id())
	if err != nil {
		return diag.Errorf("Error listing tools of Action Gateway MCP server (%s): %s", d.Id(), err)
	}

	values, err := flattenMCPServer(found.MCPServer, tools.Tools)
	if err != nil {
		return diag.FromErr(err)
	}
	for k, v := range values {
		if err := d.Set(k, v); err != nil {
			return diag.Errorf("error setting %s: %s", k, err)
		}
	}
	return nil
}

func resourceDigitalOceanActionGatewayMCPServerUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	syncUserID := d.Get("sync_user_id").(string)
	rediscover := d.HasChange("enabled_tools") || (d.HasChange("sync_user_id") && syncUserID != "")
	managed, known := enabledToolsManaged(d.GetRawConfig())
	if !known {
		managed = d.HasChange("enabled_tools")
	}
	if rediscover && !canDiscoverMCPServerTools(d) {
		if managed {
			return diag.FromErr(errEnabledToolsRequireSyncUser)
		}
		rediscover = false
	}

	if d.HasChange("description") {
		req := &godo.ActionGatewayMCPServerUpdateRequest{Description: d.Get("description").(string)}
		if _, _, err := client.ActionGateway.MCPServers.Update(ctx, d.Id(), req); err != nil {
			return diag.Errorf("Error updating Action Gateway MCP server (%s): %s", d.Id(), err)
		}
	}

	if rediscover {
		discoverCtx, cancel := discoveryContext(ctx, d.Timeout(schema.TimeoutUpdate))
		defer cancel()
		if err := discoverMCPServerTools(discoverCtx, client, d.Id(), syncUserID); err != nil {
			return diag.FromErr(err)
		}

		if managed {
			if err := setMCPServerEnabledTools(ctx, client, d.Id(), expandStringSet(d.Get("enabled_tools")), syncUserID); err != nil {
				return diag.FromErr(err)
			}
		}
	}

	return resourceDigitalOceanActionGatewayMCPServerRead(ctx, d, meta)
}

func resourceDigitalOceanActionGatewayMCPServerDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()

	_, resp, err := client.ActionGateway.MCPServers.Delete(ctx, d.Id())
	if err != nil {
		if isNotFound(resp) {
			d.SetId("")
			return nil
		}
		return diag.Errorf("Error deleting Action Gateway MCP server: %s", err)
	}

	log.Printf("[INFO] Action Gateway MCP server deleted: %s", d.Id())
	d.SetId("")
	return nil
}

// discoveryContext returns a context for tool discovery that expires before
// ctx does, so the requests that follow discovery, such as enabling tools and
// reading the server, still have time to finish when discovery times out.
func discoveryContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	reserve := timeout / 2
	if reserve > 30*time.Second {
		reserve = 30 * time.Second
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(timeout)
	}
	return context.WithDeadline(ctx, deadline.Add(-reserve))
}

// discoverMCPServerTools refreshes the server's discovered tools, waiting
// until ctx expires. Discovery that outlasts the request continues in the
// background, and discoveryFinished tells when it is done.
func discoverMCPServerTools(ctx context.Context, client *godo.Client, ref, userID string) error {
	before, _, err := client.ActionGateway.MCPServers.Get(ctx, ref)
	if err != nil {
		return fmt.Errorf("error retrieving Action Gateway MCP server (%s): %s", ref, err)
	}
	if before.MCPServer == nil {
		return fmt.Errorf("error retrieving Action Gateway MCP server (%s): response contained no server", ref)
	}
	previous := *before.MCPServer

	result, _, err := client.ActionGateway.MCPServers.Resync(ctx, ref, &godo.ActionGatewayMCPServerResyncRequest{UserID: userID})
	if err != nil {
		return fmt.Errorf("error discovering tools of Action Gateway MCP server (%s): %s", ref, err)
	}
	if result.Authorization != nil {
		return fmt.Errorf("user %q has not authorized Action Gateway MCP server %q yet; complete that user's authorization and apply again", userID, ref)
	}

	synced := result.MCPServer
	if result.Pending || synced == nil {
		deadline, _ := ctx.Deadline()
		stateConf := &retry.StateChangeConf{
			Pending: []string{"discovering"},
			Target:  []string{"done"},
			Refresh: func() (interface{}, string, error) {
				current, _, err := client.ActionGateway.MCPServers.Get(ctx, ref)
				if err != nil {
					return nil, "", err
				}
				s := current.MCPServer
				if s == nil || !discoveryFinished(&previous, s) {
					return current, "discovering", nil
				}
				return s, "done", nil
			},
			Timeout:    time.Until(deadline),
			Delay:      2 * time.Second,
			MinTimeout: 2 * time.Second,
		}
		raw, err := stateConf.WaitForStateContext(ctx)
		if err != nil {
			if previous.SyncError != "" {
				return fmt.Errorf("error waiting for tool discovery of Action Gateway MCP server (%s): %s; its previous discovery failed: %s", ref, err, previous.SyncError)
			}
			return fmt.Errorf("error waiting for tool discovery of Action Gateway MCP server (%s): %s", ref, err)
		}
		synced = raw.(*godo.ActionGatewayMCPServer)
	}

	if synced.SyncError != "" {
		return fmt.Errorf("tool discovery of Action Gateway MCP server (%s) failed: %s", ref, synced.SyncError)
	}
	return nil
}

// discoveryFinished reports whether a discovery started while the server
// looked like before has finished. The API does not reset sync_status while
// discovery runs, so only a change shows that it finished, and a discovery
// that fails again with the same error may change nothing but updated_at.
func discoveryFinished(before, now *godo.ActionGatewayMCPServer) bool {
	if now.SyncStatus == mcpSyncStatusPending && now.SyncError == "" {
		return false
	}
	return now.LastSyncedAt != before.LastSyncedAt ||
		now.SyncError != before.SyncError ||
		now.SyncStatus != before.SyncStatus ||
		now.UpdatedAt != before.UpdatedAt
}

func setMCPServerEnabledTools(ctx context.Context, client *godo.Client, ref string, slugs []string, userID string) error {
	req := &godo.ActionGatewayMCPServerToolsUpdateRequest{EnabledToolSlugs: slugs, UserID: userID}
	if req.EnabledToolSlugs == nil {
		req.EnabledToolSlugs = []string{}
	}
	if _, _, err := client.ActionGateway.MCPServers.UpdateTools(ctx, ref, req); err != nil {
		return fmt.Errorf("error enabling tools of Action Gateway MCP server (%s): %s", ref, err)
	}
	return nil
}

func flattenMCPServer(s *godo.ActionGatewayMCPServer, tools []godo.ActionGatewayMCPServerTool) (map[string]interface{}, error) {
	ttl := 0
	if s.OAuthAuthorizationTTLSeconds != "" {
		parsed, err := strconv.Atoi(s.OAuthAuthorizationTTLSeconds)
		if err != nil {
			return nil, fmt.Errorf("error parsing oauth_authorization_ttl_seconds %q: %s", s.OAuthAuthorizationTTLSeconds, err)
		}
		ttl = parsed
	}

	enabled := make([]string, 0, len(tools))
	discovered := make([]interface{}, 0, len(tools))
	for _, tool := range tools {
		if tool.Enabled {
			enabled = append(enabled, tool.ToolSlug)
		}
		discovered = append(discovered, map[string]interface{}{
			"name":              tool.Name,
			"tool_slug":         tool.ToolSlug,
			"description":       tool.Description,
			"enabled":           tool.Enabled,
			"quarantined":       tool.Quarantined,
			"quarantine_reason": tool.QuarantineReason,
		})
	}

	return map[string]interface{}{
		"server_ref":                      s.ServerRef,
		"endpoint":                        s.Endpoint,
		"transport":                       s.Transport,
		"credential_ref_source":           s.CredentialRefSource,
		"credential_ref":                  s.CredentialRef,
		"oauth_authorize_url":             s.OAuthAuthorizeURL,
		"oauth_scopes":                    s.OAuthScopes,
		"oauth_authorization_ttl_seconds": ttl,
		"description":                     s.Description,
		"enabled_tools":                   enabled,
		"sync_status":                     s.SyncStatus,
		"sync_error":                      s.SyncError,
		"last_synced_at":                  s.LastSyncedAt,
		"protocol_version":                s.ProtocolVersion,
		"tool_count":                      s.ToolCount,
		"discovered_tools":                discovered,
		"created_at":                      s.CreatedAt,
		"updated_at":                      s.UpdatedAt,
	}, nil
}

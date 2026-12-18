package registry

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const (
	expirySecondsMax         = 1576800000 // Max allowed by the API, roughly 50 years
	expirySecondsDefault     = expirySecondsMax
	oauthTokenRevokeEndpoint = "https://cloud.digitalocean.com/v1/oauth/revoke"
)

func ResourceDigitalOceanContainerRegistryDockerCredentials() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceDigitalOceanContainerRegistryDockerCredentialsCreate,
		ReadContext:   resourceDigitalOceanContainerRegistryDockerCredentialsRead,
		UpdateContext: resourceDigitalOceanContainerRegistryDockerCredentialsUpdate,
		DeleteContext: resourceDigitalOceanContainerRegistryDockerCredentialsDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"registry_name": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.NoZeroValues,
			},
			"write": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  false,
			},
			"expiry_seconds": {
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      expirySecondsDefault,
				ValidateFunc: validation.IntBetween(0, expirySecondsDefault),
			},
			"docker_credentials": {
				Type:      schema.TypeString,
				Computed:  true,
				Sensitive: true,
			},
			"credential_expiration_time": {
				Type:     schema.TypeString,
				Computed: true,
			},
		},
	}
}

func resourceDigitalOceanContainerRegistryDockerCredentialsCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return resourceDigitalOceanContainerRegistryDockerCredentialsRead(ctx, d, meta)
}

func resourceDigitalOceanContainerRegistryDockerCredentialsRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*config.CombinedConfig).GodoClient()
	registryName := d.Get("registry_name").(string)

	_, response, err := client.Registries.Get(ctx, registryName)

	if err != nil {
		if response != nil && response.StatusCode == 404 {
			d.SetId("")
			return nil
		}
		return diag.Errorf("registry %q not found: %s", registryName, err)
	}

	write := d.Get("write").(bool)
	d.SetId(registryName)
	d.Set("write", write)

	err = updateExpiredDockerCredentials(ctx, d, write, client)
	if err != nil {
		return diag.FromErr(err)
	}

	return nil
}

func resourceDigitalOceanContainerRegistryDockerCredentialsUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if d.HasChange("expiry_seconds") {
		write := d.Get("write").(bool)
		expirySeconds := d.Get("expiry_seconds").(int)
		client := meta.(*config.CombinedConfig).GodoClient()
		registryName := d.Get("registry_name").(string)
		currentTime := time.Now().UTC()
		expirationTime := currentTime.Add(time.Second * time.Duration(expirySeconds))
		d.Set("credential_expiration_time", expirationTime.Format(time.RFC3339))
		dockerConfigJSON, err := generateDockerCredentials(ctx, write, expirySeconds, client, registryName)
		if err != nil {
			return diag.FromErr(err)
		}
		d.Set("write", write)
		d.Set("docker_credentials", dockerConfigJSON)
	} else {
		if d.HasChange("write") {
			write := d.Get("write").(bool)
			expirySeconds := d.Get("expiry_seconds").(int)
			client := meta.(*config.CombinedConfig).GodoClient()
			registryName := d.Get("registry_name").(string)
			dockerConfigJSON, err := generateDockerCredentials(ctx, write, expirySeconds, client, registryName)
			if err != nil {
				return diag.FromErr(err)
			}
			d.Set("write", write)
			d.Set("docker_credentials", dockerConfigJSON)
		}
	}

	return nil
}

type DockerConfig struct {
	Auths struct {
		Registry struct {
			Auth string `json:"auth"`
		} `json:"registry.digitalocean.com"`
	} `json:"auths"`
}

func resourceDigitalOceanContainerRegistryDockerCredentialsDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	configJSON := d.Get("docker_credentials")
	var config DockerConfig
	err := json.Unmarshal([]byte(configJSON.(string)), &config)
	if err != nil {
		return diag.FromErr(err)
	}

	token, err := DecodeToken(config)
	if err != nil {
		diag.FromErr(err)
	}

	err = RevokeOAuthToken(token, oauthTokenRevokeEndpoint)
	if err != nil {
		diag.FromErr(err)
	}

	d.SetId("")
	return nil
}

func DecodeToken(config DockerConfig) (string, error) {
	// The OAuth token is used for the password and stored as a base64 encoded string.
	decoded, err := base64.StdEncoding.DecodeString(config.Auths.Registry.Auth)
	if err != nil {
		return "", err
	}

	// The decoded string is in the format "email:token"
	tokens := strings.Split(string(decoded), ":")
	if len(tokens) != 2 {
		return "", errors.New("unable to find OAuth token")
	}

	return tokens[1], nil
}

func RevokeOAuthToken(token string, endpoint string) error {
	data := url.Values{}
	data.Set("token", token)
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(data.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := http.Client{}

	resp, err := client.Do(req)

	if resp.StatusCode != http.StatusOK {
		return errors.New("error revoking token: " + http.StatusText(resp.StatusCode))
	}

	return err
}

func generateDockerCredentials(ctx context.Context, readWrite bool, expirySeconds int, client *godo.Client, registryName string) (string, error) {
	dockerCreds, response, err := client.Registries.DockerCredentials(ctx, registryName, &godo.RegistryDockerCredentialsRequest{ReadWrite: readWrite, ExpirySeconds: &expirySeconds})
	if err != nil {
		if response != nil && response.StatusCode == 404 {
			return "", fmt.Errorf("docker credentials not found: %s", err)
		}
		return "", fmt.Errorf("Error retrieving docker credentials: %s", err)
	}
	dockerConfigJSON := string(dockerCreds.DockerConfigJSON)
	return dockerConfigJSON, nil
}

func updateExpiredDockerCredentials(ctx context.Context, d *schema.ResourceData, readWrite bool, client *godo.Client) error {
	expirySeconds := d.Get("expiry_seconds").(int)
	expirationTime := d.Get("credential_expiration_time").(string)
	d.Set("expiry_seconds", expirySeconds)
	registryName := d.Get("registry_name").(string)

	currentTime := time.Now().UTC()
	if expirationTime != "" {
		expirationTime, err := time.Parse(time.RFC3339, expirationTime)
		if err != nil {
			return err
		}

		if expirationTime.Before(currentTime) {
			dockerConfigJSON, err := generateDockerCredentials(ctx, readWrite, expirySeconds, client, registryName)
			if err != nil {
				return err
			}
			d.Set("docker_credentials", dockerConfigJSON)
			expirationTime := currentTime.Add(time.Second * time.Duration(expirySeconds))
			d.Set("credential_expiration_time", expirationTime.Format(time.RFC3339))
		}

	} else {
		expirationTime := currentTime.Add(time.Second * time.Duration(expirySeconds))
		d.Set("credential_expiration_time", expirationTime.Format(time.RFC3339))
		dockerConfigJSON, err := generateDockerCredentials(ctx, readWrite, expirySeconds, client, registryName)
		if err != nil {
			return err
		}
		d.Set("docker_credentials", dockerConfigJSON)
	}
	return nil
}

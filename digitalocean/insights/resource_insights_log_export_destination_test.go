package insights

import (
	"testing"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
)

func TestExpandInsightsLogExportHeadersCreateRequiresSecretValue(t *testing.T) {
	headerSchema := insightsLogExportHeaderSchema()
	set := schema.NewSet(schema.HashResource(headerSchema), []interface{}{
		map[string]interface{}{
			"name":   "Authorization",
			"value":  "",
			"secret": true,
		},
	})

	_, err := expandInsightsLogExportHeaders(set, false)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "requires a value on create")
}

func TestExpandInsightsLogExportHeadersCreate(t *testing.T) {
	headerSchema := insightsLogExportHeaderSchema()
	set := schema.NewSet(schema.HashResource(headerSchema), []interface{}{
		map[string]interface{}{
			"name":   "Authorization",
			"value":  "Bearer token",
			"secret": true,
		},
		map[string]interface{}{
			"name":   "X-Scope-OrgID",
			"value":  "tenant-1",
			"secret": false,
		},
	})

	got, err := expandInsightsLogExportHeaders(set, false)
	assert.NoError(t, err)
	assert.Len(t, got, 2)

	byName := map[string]godo.InsightsLogExportHeader{}
	for _, h := range got {
		byName[h.Name] = h
	}
	assert.Equal(t, "Bearer token", byName["Authorization"].Value)
	assert.True(t, byName["Authorization"].Secret)
	assert.Equal(t, "tenant-1", byName["X-Scope-OrgID"].Value)
	assert.False(t, byName["X-Scope-OrgID"].Secret)
}

func TestMergeInsightsLogExportHeadersForUpdateKeepsSecrets(t *testing.T) {
	current := &godo.InsightsLogExportDestination{
		Headers: []godo.InsightsLogExportDestinationHeader{
			{Name: "Authorization", Secret: true, SecretConfigured: true},
			{Name: "X-Scope-OrgID", Value: "tenant-1", Secret: false},
		},
	}

	tfHeaders := []godo.InsightsLogExportHeader{
		{Name: "Authorization", Value: "Bearer token-from-state", Secret: true},
		{Name: "X-Scope-OrgID", Value: "tenant-2", Secret: false},
	}

	got, err := mergeInsightsLogExportHeadersForUpdate(tfHeaders, current.WritableHeaders(), nil)
	assert.NoError(t, err)
	assert.NotNil(t, got)

	byName := map[string]godo.InsightsLogExportHeader{}
	for _, h := range got {
		byName[h.Name] = h
	}
	assert.Equal(t, "", byName["Authorization"].Value, "existing secret must keep empty value")
	assert.True(t, byName["Authorization"].Secret)
	assert.Equal(t, "tenant-2", byName["X-Scope-OrgID"].Value)
}

func TestMergeInsightsLogExportHeadersForUpdateRotatesSecret(t *testing.T) {
	current := &godo.InsightsLogExportDestination{
		Headers: []godo.InsightsLogExportDestinationHeader{
			{Name: "Authorization", Secret: true, SecretConfigured: true},
		},
	}

	tfHeaders := []godo.InsightsLogExportHeader{
		{Name: "Authorization", Value: "Bearer new-token", Secret: true},
	}
	changed := map[string]string{"authorization": "Bearer new-token"}

	got, err := mergeInsightsLogExportHeadersForUpdate(tfHeaders, current.WritableHeaders(), changed)
	assert.NoError(t, err)
	assert.Equal(t, "Bearer new-token", got[0].Value)
}

func TestExpandInsightsLogExportHeadersForUpdateNeverReturnsNil(t *testing.T) {
	current := &godo.InsightsLogExportDestination{}
	d := schema.TestResourceDataRaw(t, ResourceDigitalOceanInsightsLogExportDestination().Schema, map[string]interface{}{
		"name":     "dest",
		"endpoint": "https://otlp.example.com/otlp",
	})

	got, err := expandInsightsLogExportHeadersForUpdate(d, current)
	assert.NoError(t, err)
	assert.NotNil(t, got)
	assert.Len(t, got, 0)
}

func TestExpandInsightsLogExportHeadersForUpdateNewSecretRequiresValue(t *testing.T) {
	current := &godo.InsightsLogExportDestination{
		Headers: []godo.InsightsLogExportDestinationHeader{
			{Name: "X-Scope-OrgID", Value: "tenant-1", Secret: false},
		},
	}

	headerSchema := insightsLogExportHeaderSchema()
	set := schema.NewSet(schema.HashResource(headerSchema), []interface{}{
		map[string]interface{}{
			"name":   "Authorization",
			"value":  "",
			"secret": true,
		},
	})

	d := schema.TestResourceDataRaw(t, ResourceDigitalOceanInsightsLogExportDestination().Schema, map[string]interface{}{
		"name":     "dest",
		"endpoint": "https://otlp.example.com/otlp",
		"header":   set.List(),
	})
	assert.NoError(t, d.Set("header", set))

	_, err := expandInsightsLogExportHeadersForUpdate(d, current)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "newly added")
}

func TestFlattenInsightsLogExportHeadersPreservesSecretState(t *testing.T) {
	headerSchema := insightsLogExportHeaderSchema()
	stateSet := schema.NewSet(schema.HashResource(headerSchema), []interface{}{
		map[string]interface{}{
			"name":   "Authorization",
			"value":  "Bearer keep-me",
			"secret": true,
		},
	})

	d := schema.TestResourceDataRaw(t, ResourceDigitalOceanInsightsLogExportDestination().Schema, map[string]interface{}{
		"name":     "dest",
		"endpoint": "https://otlp.example.com/otlp",
		"header":   stateSet.List(),
	})
	assert.NoError(t, d.Set("header", stateSet))

	apiHeaders := []godo.InsightsLogExportDestinationHeader{
		{Name: "Authorization", Secret: true, SecretConfigured: true},
		{Name: "X-Scope-OrgID", Value: "tenant-1", Secret: false},
	}

	got := flattenInsightsLogExportHeaders(d, apiHeaders)
	assert.Equal(t, 2, got.Len())

	byName := map[string]map[string]interface{}{}
	for _, item := range got.List() {
		m := item.(map[string]interface{})
		byName[m["name"].(string)] = m
	}
	assert.Equal(t, "Bearer keep-me", byName["Authorization"]["value"])
	assert.Equal(t, true, byName["Authorization"]["secret_configured"])
	assert.Equal(t, "tenant-1", byName["X-Scope-OrgID"]["value"])

	lostSecret := []godo.InsightsLogExportDestinationHeader{
		{Name: "Authorization", Secret: true, SecretConfigured: false},
	}
	gotLost := flattenInsightsLogExportHeaders(d, lostSecret)
	assert.Equal(t, 1, gotLost.Len())
	assert.Equal(t, "", gotLost.List()[0].(map[string]interface{})["value"])
	assert.Equal(t, false, gotLost.List()[0].(map[string]interface{})["secret_configured"])
}

func TestValidateInsightsLogExportHTTPSEndpoint(t *testing.T) {
	warns, errs := validateInsightsLogExportHTTPSEndpoint("https://otlp.example.com/otlp", "endpoint")
	assert.Empty(t, warns)
	assert.Empty(t, errs)

	_, errs = validateInsightsLogExportHTTPSEndpoint("http://otlp.example.com/otlp", "endpoint")
	assert.NotEmpty(t, errs)

	_, errs = validateInsightsLogExportHTTPSEndpoint("", "endpoint")
	assert.NotEmpty(t, errs)

	_, errs = validateInsightsLogExportHTTPSEndpoint("https://user:pass@otlp.example.com/otlp", "endpoint")
	assert.NotEmpty(t, errs)

	_, errs = validateInsightsLogExportHTTPSEndpoint("https://otlp.example.com/v1/logs", "endpoint")
	assert.NotEmpty(t, errs)
}

func TestResourceSchemasCompile(t *testing.T) {
	dest := ResourceDigitalOceanInsightsLogExportDestination()
	assert.NotNil(t, dest)
	assert.NotNil(t, dest.Schema["header"])
	assert.True(t, dest.Schema["header"].Elem.(*schema.Resource).Schema["value"].Sensitive)
	assert.NotNil(t, dest.Importer)

	policy := ResourceDigitalOceanInsightsLogExportPolicy()
	assert.NotNil(t, policy)
	assert.True(t, policy.Schema["region"].ForceNew)
	assert.NotNil(t, policy.Importer)
}

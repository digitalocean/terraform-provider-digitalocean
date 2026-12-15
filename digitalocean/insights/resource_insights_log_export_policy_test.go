package insights

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
)

func TestExpandInsightsLogExportResourceURNs(t *testing.T) {
	set := schema.NewSet(schema.HashString, []interface{}{"do:droplet:1", "do:droplet:2"})
	got := expandInsightsLogExportResourceURNs(set)
	assert.ElementsMatch(t, []string{"do:droplet:1", "do:droplet:2"}, got)

	got = expandInsightsLogExportResourceURNs(nil)
	assert.NotNil(t, got)
	assert.Len(t, got, 0)
}

func TestFlattenInsightsLogExportResourceURNs(t *testing.T) {
	got := flattenInsightsLogExportResourceURNs([]string{"do:droplet:1", ""})
	assert.Equal(t, 1, got.Len())
	assert.True(t, got.Contains("do:droplet:1"))
}

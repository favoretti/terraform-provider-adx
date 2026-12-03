package adx

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/assert"
)

const testResourceURI = "https://resource.eastus.kusto.windows.net"

func testClusterMeta(alwaysUseProviderCredentials bool) *Meta {
	return &Meta{
		DefaultClusterConfig: &ClusterConfig{
			ClientID:     "provider-id",
			ClientSecret: "provider-secret",
			TenantID:     "provider-tenant",
			URI:          "https://provider.eastus.kusto.windows.net",
		},
		AlwaysUseProviderCredentials: alwaysUseProviderCredentials,
	}
}

// A table mapping in state. With credentials, its cluster block holds the ones it was created with.
func testMappingState(uri string, withCredentials bool) *terraform.InstanceState {
	attributes := map[string]string{
		"id":            "x",
		"name":          "m",
		"database_name": "db",
		"table_name":    "t",
		"kind":          "json",
		"cluster.#":     "1",
		"cluster.0.uri": uri,
	}
	if withCredentials {
		attributes["cluster.0.client_id"] = "resource-id"
		attributes["cluster.0.client_secret"] = "resource-secret"
		attributes["cluster.0.tenant_id"] = "resource-tenant"
	}
	return &terraform.InstanceState{ID: "x", Attributes: attributes}
}

func testMappingConfig(cluster map[string]interface{}) *terraform.ResourceConfig {
	return terraform.NewResourceConfigRaw(map[string]interface{}{
		"name":          "m",
		"database_name": "db",
		"table_name":    "t",
		"kind":          "json",
		"mapping": []interface{}{
			map[string]interface{}{"column": "tf", "path": "$.tf", "datatype": "string"},
		},
		"cluster": []interface{}{cluster},
	})
}

func TestClusterConfig_resourceCredentialsOverrideProvider(t *testing.T) {
	d := resourceADXTableMapping().Data(testMappingState(testResourceURI, true))

	config := getAndExpandClusterConfigWithDefaults(context.Background(), d, testClusterMeta(false))

	assert.Equal(t, ClusterConfig{ClientID: "resource-id", ClientSecret: "resource-secret", TenantID: "resource-tenant", URI: testResourceURI}, *config)
	assert.Equal(t, "resource-secret", d.Get("cluster.0.client_secret"), "state should not change without always_use_provider_credentials")
}

func TestClusterConfig_alwaysUseProviderCredentials(t *testing.T) {
	d := resourceADXTableMapping().Data(testMappingState(testResourceURI, true))

	config := getAndExpandClusterConfigWithDefaults(context.Background(), d, testClusterMeta(true))

	assert.Equal(t, ClusterConfig{ClientID: "provider-id", ClientSecret: "provider-secret", TenantID: "provider-tenant", URI: testResourceURI}, *config)
	state := d.State().Attributes
	assert.Equal(t, "", state["cluster.0.client_id"])
	assert.Equal(t, "", state["cluster.0.client_secret"])
	assert.Equal(t, "", state["cluster.0.tenant_id"])
	assert.Equal(t, testResourceURI, state["cluster.0.uri"])
}

func TestClusterConfig_alwaysUseProviderCredentialsKeepsEmptyURI(t *testing.T) {
	d := resourceADXTableMapping().Data(testMappingState("", true))

	config := getAndExpandClusterConfigWithDefaults(context.Background(), d, testClusterMeta(true))

	assert.Equal(t, "https://provider.eastus.kusto.windows.net", config.URI, "the client should use the provider's uri")
	assert.Equal(t, "", d.State().Attributes["cluster.0.uri"], "the provider's uri must not be written to state: uri forces a replacement")
	assert.Equal(t, "", d.State().Attributes["cluster.0.client_secret"])
}

func TestClusterConfig_alwaysUseProviderCredentialsWithoutClusterBlock(t *testing.T) {
	state := testMappingState("", false)
	delete(state.Attributes, "cluster.#")
	delete(state.Attributes, "cluster.0.uri")
	d := resourceADXTableMapping().Data(state)

	config := getAndExpandClusterConfigWithDefaults(context.Background(), d, testClusterMeta(true))

	assert.Equal(t, *testClusterMeta(true).DefaultClusterConfig, *config)
	assert.Empty(t, d.Get("cluster"), "a cluster block should not be added to state")
}

func TestClusterConfigCustomDiff_resourceCredentialsInConfig(t *testing.T) {
	cluster := map[string]interface{}{"uri": testResourceURI, "client_id": "config-id", "client_secret": "config-secret", "tenant_id": "config-tenant"}

	// Without always_use_provider_credentials, credentials in the configuration end up in state.
	diff, err := resourceADXTableMapping().Diff(context.Background(), testMappingState(testResourceURI, false), testMappingConfig(cluster), testClusterMeta(false))
	assert.NoError(t, err)
	if assert.NotNil(t, diff) && assert.Contains(t, diff.Attributes, "cluster.0.client_secret") {
		assert.Equal(t, "config-secret", diff.Attributes["cluster.0.client_secret"].New)
	}

	// With it, they are not used and cause no change.
	diff, err = resourceADXTableMapping().Diff(context.Background(), testMappingState(testResourceURI, false), testMappingConfig(cluster), testClusterMeta(true))
	assert.NoError(t, err)
	if diff != nil {
		for _, key := range []string{"cluster.0.client_id", "cluster.0.client_secret", "cluster.0.tenant_id"} {
			assert.NotContains(t, diff.Attributes, key)
		}
	}
}

func TestClusterConfigCustomDiff_alwaysUseProviderCredentialsOnCreate(t *testing.T) {
	cluster := map[string]interface{}{"uri": testResourceURI, "client_id": "config-id", "client_secret": "config-secret", "tenant_id": "config-tenant"}

	diff, err := resourceADXTableMapping().Diff(context.Background(), nil, testMappingConfig(cluster), testClusterMeta(true))

	assert.NoError(t, err)
	if assert.NotNil(t, diff) {
		assert.Equal(t, testResourceURI, diff.Attributes["cluster.0.uri"].New)
		if secret, ok := diff.Attributes["cluster.0.client_secret"]; ok {
			assert.Equal(t, "", secret.New, "the secret from the configuration should not be stored")
		}
	}
}

func TestClusterConfigCustomDiff_alwaysUseProviderCredentialsStaleState(t *testing.T) {
	// State still has credentials (not refreshed yet), configuration has only the uri: no change either way.
	cluster := map[string]interface{}{"uri": testResourceURI}

	diff, err := resourceADXTableMapping().Diff(context.Background(), testMappingState(testResourceURI, true), testMappingConfig(cluster), testClusterMeta(true))

	assert.NoError(t, err)
	if diff != nil {
		for key := range diff.Attributes {
			assert.NotContains(t, key, "cluster.", "unexpected change to %s", key)
		}
	}
}

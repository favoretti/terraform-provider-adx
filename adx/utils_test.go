package adx

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUtils_unescapeEntityName(t *testing.T) {
	name := unescapeEntityName("name")
	assert.Equal(t, "name", name, "an already-unescaped name should have been left alone")

	name = unescapeEntityName("['name']")
	assert.Equal(t, "name", name, "name should have had adx escaping removed")
}

func TestUtils_policyEntityName(t *testing.T) {
	assert.Equal(t, "['test-db']", policyEntityName("database", "test-db"), "a name with a dash should have been escaped")
	assert.Equal(t, "['my-table']", policyEntityName("table", "['my-table']"), "an already-escaped name should have been left alone")
	assert.Equal(t, "MyTable.['col-x']", policyEntityName("column", "MyTable.['col-x']"), "a column path should have been left alone")
}

package catalog_test

import (
	"testing"

	"github.com/m7medvision/go-clean-template/internal/entity/catalog"
	"github.com/stretchr/testify/assert"
)

func TestEventTypesHaveUniqueNamesAndAVersion(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}

	for _, e := range catalog.EventTypes() {
		assert.False(t, seen[e.EventType()], "%s is listed twice", e.EventType())
		assert.GreaterOrEqual(t, e.SchemaVersion(), 1, "%s has no schema version", e.EventType())

		seen[e.EventType()] = true
	}
}

package graphql_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/m7medvision/go-clean-template/internal/controller/graphql/generated"
	"github.com/m7medvision/go-clean-template/internal/entity"
	mongotask "github.com/m7medvision/go-clean-template/internal/entity/mongo/task"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The schema's defaults and enums document the domain's rules: every list's limit defaults to
// entity.DefaultPageLimit, and TaskStatus has a value for each of taskentity.TaskStatuses, named after
// it.
func TestTheSchemaDocumentsTheDomainsRules(t *testing.T) {
	t.Parallel()

	schema := generated.NewExecutableSchema(generated.Config{}).Schema()

	limits := 0

	for _, typ := range schema.Types {
		for _, field := range typ.Fields {
			for _, arg := range field.Arguments {
				if arg.Name != "limit" {
					continue
				}

				limits++

				require.NotNil(t, arg.DefaultValue, typ.Name+"."+field.Name)
				assert.Equal(t, strconv.Itoa(entity.DefaultPageLimit), arg.DefaultValue.Raw, typ.Name+"."+field.Name)
			}
		}
	}

	assert.Positive(t, limits)

	status := schema.Types["TaskStatus"]
	require.NotNil(t, status)

	var values []taskentity.TaskStatus
	for _, v := range status.EnumValues {
		values = append(values, taskentity.TaskStatus(strings.ToLower(v.Name)))
	}

	assert.Equal(t, taskentity.TaskStatuses(), values)

	priority := schema.Types["TaskPriority"]
	require.NotNil(t, priority)

	var priorities []mongotask.Priority
	for _, v := range priority.EnumValues {
		priorities = append(priorities, mongotask.Priority(strings.ToLower(v.Name)))
	}

	assert.Equal(t, mongotask.Priorities(), priorities)
}

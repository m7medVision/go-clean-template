// Package catalog lists every domain event the store can decode. Domain packages import entity, so
// the list cannot live in entity: that import would cycle.
package catalog

import (
	"slices"

	"github.com/m7medvision/go-clean-template/internal/entity"
	exchangeentity "github.com/m7medvision/go-clean-template/internal/entity/exchange"
	passkeyentity "github.com/m7medvision/go-clean-template/internal/entity/passkey"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
)

// EventTypes lists one zero value of every event type. The store decodes only these, so a new
// event needs an entry here.
func EventTypes() []entity.Event {
	return slices.Concat(
		taskentity.TaskEvents(),
		userentity.UserEvents(),
		exchangeentity.ConversionEvents(),
		passkeyentity.PasskeyEvents(),
	)
}

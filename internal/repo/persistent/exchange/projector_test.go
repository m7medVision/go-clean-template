package exchange_test

import (
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
	taskentity "github.com/m7medvision/go-clean-template/internal/entity/task"
	"github.com/m7medvision/go-clean-template/internal/repo/persistent/exchange"
	"github.com/stretchr/testify/require"
)

func at() time.Time { return time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC) }

func rateDate() time.Time { return time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC) }

func TestTheExchangeProjectorHasACaseForEveryEventItHandles(t *testing.T) {
	t.Parallel()

	for _, e := range exchange.NewProjector(nil).Handles() {
		require.NotErrorIs(t, exchange.ApplyExchange(e), entity.ErrUnhandledEvent, e.EventType())
	}

	require.ErrorIs(t, exchange.ApplyExchange(taskentity.TaskDeleted{}), entity.ErrUnhandledEvent)
}

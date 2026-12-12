package projection

import (
	"context"
	"fmt"
	"time"

	"github.com/m7medvision/go-clean-template/internal/repo/persistent/models"
	"github.com/m7medvision/go-clean-template/pkg/antdb"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/skudra-go/ant"
)

const _lagTimeout = 2 * time.Second

// _scratchPrefix matches stream ids the store's own tests write. They are not part of the lag.
const _scratchPrefix = `\_%`

// LagCollector reports projection_lag_events{projector}: how many events each projector and
// event handler is behind the last one stored. It reads the checkpoints on every scrape, so the app,
// which serves /metrics, reports the lag of subscribers that run in the worker.
type LagCollector struct {
	db   *antdb.DB
	desc *prometheus.Desc
}

func NewLagCollector(db *antdb.DB) *LagCollector {
	return &LagCollector{
		db: db,
		desc: prometheus.NewDesc("projection_lag_events",
			"Events stored after each projector's or event handler's checkpoint.", []string{"projector"}, nil),
	}
}

func (c *LagCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.desc
}

func (c *LagCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), _lagTimeout)
	defer cancel()

	rows, err := c.lag(ctx)
	if err != nil {
		ch <- prometheus.NewInvalidMetric(c.desc, fmt.Errorf("projection - LagCollector: %w", err))

		return
	}

	for _, row := range rows {
		ch <- prometheus.MustNewConstMetric(c.desc, prometheus.GaugeValue, float64(row.lag), row.name)
	}
}

type lagRow struct {
	name string
	lag  int64
}

func (c *LagCollector) lag(ctx context.Context) ([]lagRow, error) {
	db := c.db.Context(ctx)

	head, err := ant.MaxOf(ctx,
		db.Events.Where(ant.Not(ant.Like(&models.Events.StreamID, _scratchPrefix))),
		&models.Events.Position)
	if err != nil {
		return nil, fmt.Errorf("Events.Max: %w", err)
	}

	checkpoints, err := db.ProjectionCheckpoints.OrderBy(&models.ProjectionCheckpoints.Name).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("ProjectionCheckpoints.All: %w", err)
	}

	rows := make([]lagRow, 0, len(checkpoints))
	for _, checkpoint := range checkpoints {
		rows = append(rows, lagRow{name: checkpoint.Name, lag: head - checkpoint.Position})
	}

	return rows, nil
}

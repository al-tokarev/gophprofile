package metrics

import (
	"context"

	"github.com/al-tokarev/gophprofile/internal/broker"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

func RegisterInfraMetrics(db *pgxpool.Pool, br *broker.RabbitMQ) error {
	meter := otel.Meter("gophprofile-infra")

	_, err := meter.Int64ObservableGauge("db_connections",
		metric.WithDescription("DB pool connections"),
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			stat := db.Stat()
			o.Observe(int64(stat.TotalConns()), metric.WithAttributes(attribute.String("state", "total")))
			o.Observe(int64(stat.IdleConns()), metric.WithAttributes(attribute.String("state", "idle")))
			o.Observe(int64(stat.AcquiredConns()), metric.WithAttributes(attribute.String("state", "acquired")))
			return nil
		}),
	)
	if err != nil {
		return err
	}

	_, err = meter.Int64ObservableGauge("rabbitmq_queue_messages",
		metric.WithDescription("RabbitMQ queue depth"),
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			for _, q := range []string{"avatar.uploaded", "avatar.delete"} {
				n, err := br.QueueLength(q)
				if err != nil {
					continue
				}
				o.Observe(int64(n), metric.WithAttributes(attribute.String("queue", q)))
			}
			return nil
		}),
	)
	return err
}

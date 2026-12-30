package metrics

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type Metrics struct {
	uploadsTotal   metric.Int64Counter
	uploadDuration metric.Float64Histogram
}

func InitMetrics(serviceName string) (*Metrics, error) {
	meter := otel.Meter(serviceName)

	m := &Metrics{}
	var err error

	m.uploadsTotal, err = meter.Int64Counter("avatars_uploads_total",
		metric.WithDescription("Total number of avatar uploads"),
	)
	if err != nil {
		return nil, fmt.Errorf("uploadsTotal: %w", err)
	}

	m.uploadDuration, err = meter.Float64Histogram("avatars_upload_duration_seconds",
		metric.WithDescription("Avatar upload duration"),
		metric.WithExplicitBucketBoundaries(
			0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10,
		),
	)
	if err != nil {
		return nil, fmt.Errorf("uploadDuration: %w", err)
	}

	return m, nil
}

func (m *Metrics) RecordUpload(ctx context.Context, status string, durationSeconds float64) {
	attrs := metric.WithAttributes(attribute.String("status", status))
	m.uploadsTotal.Add(ctx, 1, attrs)
	m.uploadDuration.Record(ctx, durationSeconds, attrs)
}

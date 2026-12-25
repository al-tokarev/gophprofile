package metrics

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var (
	uploadsTotal   metric.Int64Counter
	uploadDuration metric.Float64Histogram
	storageUsage   metric.Int64UpDownCounter
)

func InitMetrics(serviceName string) error {
	meter := otel.Meter(serviceName)

	var err error

	uploadsTotal, err = meter.Int64Counter("avatars_uploads_total",
		metric.WithDescription("Total number of avatar uploads"),
	)
	if err != nil {
		return fmt.Errorf("uploadsTotal: %w", err)
	}

	uploadDuration, err = meter.Float64Histogram("avatars_upload_duration_seconds",
		metric.WithDescription("Avatar upload duration"),
	)
	if err != nil {
		return fmt.Errorf("uploadDuration: %w", err)
	}

	storageUsage, err = meter.Int64UpDownCounter("avatars_storage_bytes",
		metric.WithDescription("Total storage used by avatars"),
	)
	if err != nil {
		return fmt.Errorf("storageUsage: %w", err)
	}

	return nil
}

func RecordUpload(ctx context.Context, status string, durationSeconds float64) {
	attrs := metric.WithAttributes(attribute.String("status", status))
	uploadsTotal.Add(ctx, 1, attrs)
	uploadDuration.Record(ctx, durationSeconds, attrs)
}

func AddStorage(ctx context.Context, size int64, userID string) {
	storageUsage.Add(ctx, size, metric.WithAttributes(attribute.String("user_id", userID)))
}

func SubStorage(ctx context.Context, size int64, userID string) {
	storageUsage.Add(ctx, -size, metric.WithAttributes(attribute.String("user_id", userID)))
}

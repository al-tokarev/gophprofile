package observability

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/al-tokarev/gophprofile/internal/config"
	observabilitylogging "github.com/al-tokarev/gophprofile/internal/observability/logging"
	"github.com/al-tokarev/gophprofile/internal/observability/metrics"
	"github.com/al-tokarev/gophprofile/internal/observability/tracing"
)

func Init(ctx context.Context, cfg *config.Options, serviceName string) (*slog.Logger, *metrics.Metrics, func(context.Context) error, error) {
	logger, loggingShutdown, err := observabilitylogging.InitLoggerProvider(ctx, cfg.OTLPLogsEndpoint, serviceName, cfg.LogLevel)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("init logging: %w", err)
	}

	tracingShutdown, err := tracing.InitTracerProvider(ctx, cfg.OTLPTracesEndpoint, serviceName, cfg.SamplingRatio)
	if err != nil {
		_ = loggingShutdown(ctx)
		return nil, nil, nil, fmt.Errorf("init tracing: %w", err)
	}

	metricsShutdown, err := metrics.InitMeterProvider(ctx, cfg.OTLPMetricsEndpoint, serviceName)
	if err != nil {
		_ = tracingShutdown(ctx)
		_ = loggingShutdown(ctx)
		return nil, nil, nil, fmt.Errorf("init metrics: %w", err)
	}

	mtrcs, err := metrics.InitMetrics(serviceName)
	if err != nil {
		_ = metricsShutdown(ctx)
		_ = tracingShutdown(ctx)
		_ = loggingShutdown(ctx)
		return nil, nil, nil, fmt.Errorf("init metrics: %w", err)
	}

	return logger, mtrcs, func(ctx context.Context) error {
		var errs []error
		if err := metricsShutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("shutdown metrics: %w", err))
		}
		if err := tracingShutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("shutdown tracing: %w", err))
		}
		if err := loggingShutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("shutdown logging: %w", err))
		}
		return errors.Join(errs...)
	}, nil
}

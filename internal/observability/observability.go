package observability

import (
	"context"
	"errors"
	"fmt"

	"github.com/al-tokarev/gophprofile/internal/config"
	obervabilitylogging "github.com/al-tokarev/gophprofile/internal/observability/logging"
	"github.com/al-tokarev/gophprofile/internal/observability/metrics"
	"github.com/al-tokarev/gophprofile/internal/observability/tracing"
)

func Init(ctx context.Context, cfg *config.Options, serviceName string) (func(context.Context) error, error) {
	_, loggingShutdown, err := obervabilitylogging.InitLoggerProvider(ctx, cfg.OTLPLogsEndpoint, serviceName)
	if err != nil {
		return nil, fmt.Errorf("init logging: %w", err)
	}

	tracingShutdown, err := tracing.InitTracerProvider(ctx, cfg.OTLPTracesEndpoint, serviceName)
	if err != nil {
		_ = loggingShutdown(ctx)
		return nil, fmt.Errorf("init tracing: %w", err)
	}

	metricsShutdown, err := metrics.InitMeterProvider(ctx, cfg.OTLPMetricsEndpoint, serviceName)
	if err != nil {
		_ = tracingShutdown(ctx)
		_ = loggingShutdown(ctx)
		return nil, fmt.Errorf("init metrics: %w", err)
	}

	if err := metrics.InitMetrics(serviceName); err != nil {
		_ = metricsShutdown(ctx)
		_ = tracingShutdown(ctx)
		_ = loggingShutdown(ctx)
		return nil, fmt.Errorf("init metrics: %w", err)
	}

	return func(ctx context.Context) error {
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

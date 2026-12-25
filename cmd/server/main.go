package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/al-tokarev/gophprofile/internal/broker"
	"github.com/al-tokarev/gophprofile/internal/config"
	"github.com/al-tokarev/gophprofile/internal/database"
	"github.com/al-tokarev/gophprofile/internal/database/migrations"
	"github.com/al-tokarev/gophprofile/internal/handler"
	avatarrepository "github.com/al-tokarev/gophprofile/internal/modules/avatar/repository"
	avatarservice "github.com/al-tokarev/gophprofile/internal/modules/avatar/service"
	avatartransport "github.com/al-tokarev/gophprofile/internal/modules/avatar/transport"
	"github.com/al-tokarev/gophprofile/internal/observability"
	"github.com/al-tokarev/gophprofile/internal/observability/metrics"
	"github.com/al-tokarev/gophprofile/internal/router"
	"github.com/al-tokarev/gophprofile/internal/s3"
	"github.com/al-tokarev/gophprofile/internal/transport"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/joho/godotenv"
)

// main - точка входа в приложение
func main() {
	if err := run(); err != nil {
		log.Fatal(err.Error())
	}
}

// run инициализирует и запускает приложение
func run() error {
	err := godotenv.Load()
	if err != nil {
		log.Printf("load .env file: %v", err)
	}

	cfg, err := config.NewConfig(os.Args[1:])
	if err != nil {
		return err
	}

	if _, port, err := net.SplitHostPort(cfg.HTTPAddr); err != nil {
		return fmt.Errorf("incorrect host: %w", err)
	} else if _, err := strconv.Atoi(port); err != nil {
		return fmt.Errorf("incorrect port: %w", err)
	}

	shutdown, err := observability.Init(context.Background(), cfg, "gophprofile-server")
	if err != nil {
		return fmt.Errorf("init observability: %w", err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdown(shutdownCtx); err != nil {
			slog.Error("observability shutdown failed", "error", err)
		}
	}()

	if err := runMigrations(cfg.DatabaseDSN); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	db, err := database.NewPool(cfg.DatabaseDSN)
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	defer db.Close()

	s3manager, err := s3.NewS3Manager(cfg.S3Endpoint, cfg.S3Bucket, cfg.S3AccessKeyID, cfg.S3SecretAccessKey, false)
	if err != nil {
		return fmt.Errorf("s3: %w", err)
	}

	br, err := broker.NewRabbitMQ(cfg.RabbitURL)
	if err != nil {
		return fmt.Errorf("rabbitmq: %w", err)
	}
	defer br.Close()

	if err := metrics.RegisterInfraMetrics(db, br); err != nil {
		return fmt.Errorf("register infra metrics: %w", err)
	}

	avatarRepository := avatarrepository.NewRepository(db)
	avatarService := avatarservice.NewService(avatarRepository, s3manager, br)
	avatarHandler := avatartransport.NewHandler(avatarService, cfg.MaxUploadByteSize)

	healthHandler := transport.NewHealthHandler(db, s3manager, br)

	h := router.NewRouter(handler.NewHandler(avatarHandler, healthHandler))

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           h,
		ReadTimeout:       5 * time.Second,
		ReadHeaderTimeout: 3 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info("Server is starting", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		slog.Info("Shutdown signal received")
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("server error: %w", err)
		}
		return nil
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("server shutdown: %w", err)
	}
	slog.Info("Server stopped gracefully")
	return nil
}

func runMigrations(dsn string) error {
	source, err := iofs.New(migrations.Files, ".")
	if err != nil {
		return fmt.Errorf("create migration source: %w", err)
	}

	m, err := migrate.NewWithSourceInstance("iofs", source, dsn)
	if err != nil {
		return fmt.Errorf("create migrate: %w", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("run migrations: %w", err)
	}
	return nil
}

package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/al-tokarev/gophprofile/internal/broker"
	"github.com/al-tokarev/gophprofile/internal/config"
	"github.com/al-tokarev/gophprofile/internal/database"
	avatarrepository "github.com/al-tokarev/gophprofile/internal/modules/avatar/repository"
	"github.com/al-tokarev/gophprofile/internal/observability"
	"github.com/al-tokarev/gophprofile/internal/s3"
	"github.com/al-tokarev/gophprofile/internal/worker"
	"github.com/joho/godotenv"
	"golang.org/x/sync/errgroup"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	err := godotenv.Load()
	if err != nil {
		log.Printf("load .env file: %v", err)
	}

	cfg, err := config.NewConfig(os.Args[1:])
	if err != nil {
		return err
	}

	shutdown, err := observability.Init(context.Background(), cfg, "gophprofile-worker")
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

	db, err := database.NewPool(cfg.DatabaseDSN)
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	defer db.Close()

	s3m, err := s3.NewS3Manager(cfg.S3Endpoint, cfg.S3Bucket, cfg.S3AccessKeyID, cfg.S3SecretAccessKey, false)
	if err != nil {
		return fmt.Errorf("s3: %w", err)
	}

	repo := avatarrepository.NewRepository(db)

	br, err := broker.NewRabbitMQ(cfg.RabbitURL)
	if err != nil {
		return fmt.Errorf("rabbitmq: %w", err)
	}
	defer br.Close()

	w := worker.New(repo, s3m)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		return br.Consume(gctx, "avatar.uploaded", w.HandleUploadEvent)
	})
	g.Go(func() error {
		return br.Consume(gctx, "avatar.delete", w.HandleDeleteEvent)
	})

	slog.Info("worker started", "queues", []string{"avatar.uploaded", "avatar.delete"})

	if err := g.Wait(); err != nil {
		return fmt.Errorf("worker: %w", err)
	}

	slog.Info("worker stopped gracefully")
	return nil
}

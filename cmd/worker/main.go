package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/al-tokarev/gophprofile/internal/broker"
	"github.com/al-tokarev/gophprofile/internal/config"
	"github.com/al-tokarev/gophprofile/internal/database"
	"github.com/al-tokarev/gophprofile/internal/logger"
	avatarrepository "github.com/al-tokarev/gophprofile/internal/modules/avatar/repository"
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

	l, err := logger.NewLogger(cfg.AppENV)
	if err != nil {
		return err
	}

	db, err := database.NewPool(cfg.DatabaseDSN)
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	defer db.Close()

	s3m, err := s3.NewS3Manager(cfg.S3Endpoint, cfg.S3Bucket, cfg.S3AccessKeyID, cfg.S3SecretAccessKey, false)
	if err != nil {
		return fmt.Errorf("s3: %w", err)
	}

	repo := avatarrepository.NewRepository(db, l)

	br, err := broker.NewRabbitMQ(cfg.RabbitURL, l)
	if err != nil {
		return fmt.Errorf("rabbitmq: %w", err)
	}
	defer br.Close()

	w := worker.New(repo, s3m, l)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		return br.Consume(gctx, "avatar.uploaded", w.HandleUploadEvent)
	})
	g.Go(func() error {
		return br.Consume(gctx, "avatar.delete", w.HandleDeleteEvent)
	})

	l.Infow("worker started", "queues", []string{"avatar.uploaded", "avatar.delete"})

	if err := g.Wait(); err != nil {
		return fmt.Errorf("worker: %w", err)
	}

	l.Infow("worker stopped gracefully")
	return nil
}

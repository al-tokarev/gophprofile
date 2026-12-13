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

	l, err := logger.NewLogger()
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

	errCh := make(chan error, 2)

	go func() {
		errCh <- br.Consume(ctx, "avatar.uploaded", w.HandleUploadEvent)
	}()
	go func() {
		errCh <- br.Consume(ctx, "avatar.delete", w.HandleDeleteEvent)
	}()

	l.Infow("worker started", "queues", []string{"avatar.uploaded", "avatar.delete"})

	select {
	case <-ctx.Done():
		l.Infow("worker shutdown signal received")
	case err := <-errCh:
		if err != nil {
			return err
		}
	}
	return nil
}

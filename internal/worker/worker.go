package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/al-tokarev/gophprofile/internal/broker"
	"github.com/al-tokarev/gophprofile/internal/modules/avatar"
	"github.com/disintegration/imaging"
	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
)

type S3Client interface {
	GetObject(ctx context.Context, key string) (io.ReadCloser, error)
	PutObject(ctx context.Context, key string, size int64, body io.Reader, contentType string) error
	DeleteObject(ctx context.Context, key string) error
}

type Repository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*avatar.Avatar, error)
	UpdateProcessingStatus(ctx context.Context, id uuid.UUID, status string, thumbs map[string]string) error
}

// Worker обрабатывает события из RabbitMQ.
type Worker struct {
	repo   Repository
	s3     S3Client
	logger *slog.Logger
}

func New(repo Repository, s3 S3Client, logger *slog.Logger) *Worker {
	return &Worker{repo: repo, s3: s3, logger: logger}
}

// HandleUploadEvent создаёт миниатюры 100x100 и 300x300.
func (w *Worker) HandleUploadEvent(ctx context.Context, body []byte) error {
	var e broker.AvatarUploadEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return permanent(fmt.Errorf("unmarshal upload event: %w", err))
	}

	w.logger.InfoContext(ctx, "handle upload", "avatar_id", e.AvatarID)

	ava, err := w.repo.FindByID(ctx, e.AvatarID)
	if err != nil {
		if errors.Is(err, avatar.ErrNotFound) {
			return permanent(fmt.Errorf("find avatar: %w", err))
		}
		return fmt.Errorf("find avatar: %w", err)
	}
	if ava.ProcessingStatus == avatar.ProcessingStatusCompleted {
		w.logger.InfoContext(ctx, "avatar already processed", "avatar_id", e.AvatarID)
		return nil
	}

	if err := w.repo.UpdateProcessingStatus(ctx, ava.ID, avatar.ProcessingStatusProcessing, nil); err != nil {
		if errors.Is(err, avatar.ErrNotFound) {
			return permanent(fmt.Errorf("set processing: %w", err))
		}
		return fmt.Errorf("set processing: %w", err)
	}

	obj, err := w.s3.GetObject(ctx, ava.S3Key)
	if err != nil {
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			if uerr := w.repo.UpdateProcessingStatus(ctx, ava.ID, avatar.ProcessingStatusFailed, nil); uerr != nil {
				if errors.Is(uerr, avatar.ErrNotFound) {
					return permanent(fmt.Errorf("set failed: %w", uerr))
				}
				return fmt.Errorf("set failed: %w", uerr)
			}
			return permanent(fmt.Errorf("get object %s: %w", ava.S3Key, err))
		}
		return fmt.Errorf("get object: %w", err)
	}
	defer obj.Close()

	data, err := io.ReadAll(obj)
	if err != nil {
		return fmt.Errorf("read object: %w", err)
	}

	img, err := imaging.Decode(bytes.NewReader(data))
	if err != nil {
		if err := w.repo.UpdateProcessingStatus(ctx, ava.ID, avatar.ProcessingStatusFailed, nil); err != nil {
			if errors.Is(err, avatar.ErrNotFound) {
				return permanent(fmt.Errorf("set failed: %w", err))
			}
			return fmt.Errorf("set failed: %w", err)
		}
		return permanent(fmt.Errorf("decode image: %w", err))
	}

	thumbs := make(map[string]string)
	sizes := []struct {
		name string
		w, h int
	}{
		{"100x100", 100, 100},
		{"300x300", 300, 300},
	}

	for _, s := range sizes {
		resized := imaging.Fit(img, s.w, s.h, imaging.Lanczos)
		var buf bytes.Buffer
		if err := imaging.Encode(&buf, resized, imaging.JPEG); err != nil {
			return fmt.Errorf("encode thumb %s: %w", s.name, err)
		}

		key := fmt.Sprintf("thumbnails/%s/%s.jpg", ava.ID, s.name)
		if err := w.s3.PutObject(ctx, key, int64(buf.Len()), &buf, "image/jpeg"); err != nil {
			return fmt.Errorf("put thumb %s: %w", key, err)
		}
		thumbs[s.name] = key
	}

	if err := w.repo.UpdateProcessingStatus(ctx, ava.ID, avatar.ProcessingStatusCompleted, thumbs); err != nil {
		if errors.Is(err, avatar.ErrNotFound) {
			return permanent(fmt.Errorf("set completed: %w", err))
		}
		return fmt.Errorf("set completed: %w", err)
	}

	w.logger.InfoContext(ctx, "avatar processed", "avatar_id", e.AvatarID, "thumbs", thumbs)
	return nil
}

// HandleDeleteEvent удаляет оригинал и миниатюры из S3.
func (w *Worker) HandleDeleteEvent(ctx context.Context, body []byte) error {
	var e broker.AvatarDeleteEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return permanent(fmt.Errorf("unmarshal delete event: %w", err))
	}

	var errs []error
	for _, key := range e.S3Keys {
		if err := w.s3.DeleteObject(ctx, key); err != nil {
			errs = append(errs, fmt.Errorf("delete object %s: %w", key, err))
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	w.logger.InfoContext(ctx, "avatar files deleted", "avatar_id", e.AvatarID)
	return nil
}

func permanent(err error) error {
	return fmt.Errorf("%w: %w", broker.ErrPermanent, err)
}

package avatarservice

//go:generate mockgen -destination=mocks/mock_s3.go -package=mocks github.com/al-tokarev/gophprofile/internal/modules/avatar/service S3Manager
//go:generate mockgen -destination=mocks/mock_publisher.go -package=mocks github.com/al-tokarev/gophprofile/internal/modules/avatar/service EventPublisher

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/al-tokarev/gophprofile/internal/broker"
	"github.com/al-tokarev/gophprofile/internal/modules/avatar"
	avatardto "github.com/al-tokarev/gophprofile/internal/modules/avatar/dto"
	"github.com/al-tokarev/gophprofile/internal/observability/metrics"
	"github.com/google/uuid"
)

type EventPublisher interface {
	Publish(ctx context.Context, routingKey string, event any) error
}

type S3Manager interface {
	DeleteObject(ctx context.Context, key string) error
	GetObject(ctx context.Context, key string) (io.ReadCloser, error)
	PutObject(ctx context.Context, key string, size int64, body io.Reader, contentType string) error
}

type AvatarService struct {
	repo      AvatarRepository
	s3manager S3Manager
	broker    EventPublisher
}

func NewService(repo AvatarRepository, s3manager S3Manager, broker EventPublisher) *AvatarService {
	return &AvatarService{
		repo:      repo,
		s3manager: s3manager,
		broker:    broker,
	}
}

func (s *AvatarService) Create(ctx context.Context, in avatardto.UploadInput) (*avatar.Avatar, error) {
	start := time.Now()
	status := "ok"
	defer func() {
		metrics.RecordUpload(ctx, status, time.Since(start).Seconds())
	}()

	avatarID := uuid.New()
	ext := s.extFromMime(in.MimeType)
	s3Key := fmt.Sprintf("avatars/%s/%s/original%s", in.UserID, avatarID, ext)

	a := &avatar.Avatar{
		ID:           avatarID,
		UserID:       in.UserID,
		FileName:     in.FileName,
		MimeType:     in.MimeType,
		SizeBytes:    in.Size,
		S3Key:        s3Key,
		UploadStatus: avatar.UploadStatusUploaded,
	}

	err := s.s3manager.PutObject(ctx, a.S3Key, a.SizeBytes, in.Content, a.MimeType)
	if err != nil {
		status = "fail"
		return nil, fmt.Errorf("err by put object: %w", err)
	}

	createdA, err := s.repo.Create(ctx, a)
	if err != nil {
		status = "fail"
		if delErr := s.s3manager.DeleteObject(ctx, a.S3Key); delErr != nil {
			slog.ErrorContext(ctx, "compensate delete object failed",
				"avatar_id", a.ID,
				"s3_key", a.S3Key,
				"error", delErr,
			)
		}
		return nil, fmt.Errorf("by create: %w", err)
	}
	metrics.AddStorage(ctx, createdA.SizeBytes, createdA.UserID)

	if err := s.broker.Publish(ctx, "avatar.uploaded", broker.AvatarUploadEvent{
		AvatarID: createdA.ID,
		UserID:   createdA.UserID,
		S3Key:    createdA.S3Key,
	}); err != nil {
		slog.ErrorContext(ctx, "publish upload event failed", "avatar_id", createdA.ID, "error", err)
	}

	return createdA, nil
}

func (s *AvatarService) GetMetaByID(ctx context.Context, id uuid.UUID) (*avatar.Avatar, error) {
	return s.repo.FindByID(ctx, id)
}

func (s *AvatarService) GetFileByID(ctx context.Context, id uuid.UUID) (io.ReadCloser, string, error) {
	ava, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, "", fmt.Errorf("find avatar %s: %w", id, err)
	}

	body, err := s.s3manager.GetObject(ctx, ava.S3Key)
	if err != nil {
		return nil, "", fmt.Errorf("get object %s: %w", ava.S3Key, err)
	}

	return body, ava.MimeType, nil
}

func (s *AvatarService) GetFileByUserID(ctx context.Context, userID string) (io.ReadCloser, string, error) {
	ava, err := s.repo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, "", fmt.Errorf("find avatar for user %s: %w", userID, err)
	}

	body, err := s.s3manager.GetObject(ctx, ava.S3Key)
	if err != nil {
		return nil, "", fmt.Errorf("get object %s: %w", ava.S3Key, err)
	}

	return body, ava.MimeType, nil
}

func (s *AvatarService) GetList(ctx context.Context, userID string) ([]avatar.Avatar, error) {
	return s.repo.FindAll(ctx, userID)
}

func (s *AvatarService) DeleteByID(ctx context.Context, id uuid.UUID, userID string) (*avatar.Avatar, error) {
	ava, err := s.repo.DeleteByID(ctx, id, userID)
	if err != nil {
		return nil, err
	}

	metrics.SubStorage(ctx, ava.SizeBytes, ava.UserID)

	keys := []string{ava.S3Key}
	for _, k := range ava.ThumbnailS3Keys {
		keys = append(keys, k)
	}

	if err := s.broker.Publish(ctx, "avatar.delete", broker.AvatarDeleteEvent{
		AvatarID: ava.ID,
		S3Keys:   keys,
	}); err != nil {
		slog.ErrorContext(ctx, "publish delete event failed", "avatar_id", ava.ID, "error", err)
	}

	return ava, nil
}

func (s *AvatarService) DeleteByUserID(ctx context.Context, userID string) (*avatar.Avatar, error) {
	ava, err := s.repo.DeleteByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	metrics.SubStorage(ctx, ava.SizeBytes, ava.UserID)

	keys := []string{ava.S3Key}
	for _, k := range ava.ThumbnailS3Keys {
		keys = append(keys, k)
	}

	if err := s.broker.Publish(ctx, "avatar.delete", broker.AvatarDeleteEvent{
		AvatarID: ava.ID,
		S3Keys:   keys,
	}); err != nil {
		slog.ErrorContext(ctx, "publish delete event failed", "avatar_id", ava.ID, "error", err)
	}

	return ava, nil
}

func (s *AvatarService) extFromMime(mime string) string {
	switch mime {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	default:
		return ""
	}
}

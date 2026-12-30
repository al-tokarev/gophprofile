package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"log/slog"
	"testing"

	"github.com/al-tokarev/gophprofile/internal/broker"
	"github.com/al-tokarev/gophprofile/internal/modules/avatar"
	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/require"
)

// fakeRepo — фейковая реализация Repository для тестов.
type fakeRepo struct {
	findByIDFn         func(ctx context.Context, id uuid.UUID) (*avatar.Avatar, error)
	updateProcessingFn func(ctx context.Context, id uuid.UUID, status string, thumbs map[string]string) error
	statuses           []string
}

func (f *fakeRepo) FindByID(ctx context.Context, id uuid.UUID) (*avatar.Avatar, error) {
	if f.findByIDFn != nil {
		return f.findByIDFn(ctx, id)
	}
	return nil, errors.New("findByIDFn is not set")
}

func (f *fakeRepo) UpdateProcessingStatus(ctx context.Context, id uuid.UUID, status string, thumbs map[string]string) error {
	f.statuses = append(f.statuses, status)
	if f.updateProcessingFn != nil {
		return f.updateProcessingFn(ctx, id, status, thumbs)
	}
	return nil
}

// fakeS3 — фейковая реализация S3Client для тестов.
type fakeS3 struct {
	getObjectFn func(ctx context.Context, key string) (io.ReadCloser, error)
	putObjectFn func(ctx context.Context, key string, size int64, body io.Reader, contentType string) error
	deleteFn    func(ctx context.Context, key string) error
}

func (f *fakeS3) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	if f.getObjectFn != nil {
		return f.getObjectFn(ctx, key)
	}
	return nil, errors.New("getObjectFn is not set")
}

func (f *fakeS3) PutObject(ctx context.Context, key string, size int64, body io.Reader, contentType string) error {
	if f.putObjectFn != nil {
		return f.putObjectFn(ctx, key, size, body, contentType)
	}
	return nil
}

func (f *fakeS3) DeleteObject(ctx context.Context, key string) error {
	if f.deleteFn != nil {
		return f.deleteFn(ctx, key)
	}
	return nil
}

// makeJPEG генерирует маленький валидный JPEG (10x10).
func makeJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, nil))
	return buf.Bytes()
}

func TestHandleUploadEvent(t *testing.T) {
	validJPEG := makeJPEG(t)
	avatarID := uuid.New()
	validEvent, err := json.Marshal(broker.AvatarUploadEvent{
		AvatarID: avatarID,
		UserID:   "user1",
		S3Key:    "avatars/user1/x/original.jpg",
	})
	require.NoError(t, err)

	tests := []struct {
		name          string
		body          []byte
		repo          *fakeRepo
		s3            *fakeS3
		wantErr       bool
		wantPermanent bool
		wantStatuses  []string
	}{
		{
			name:          "invalid json",
			body:          []byte(`{`),
			wantErr:       true,
			wantPermanent: true,
		},
		{
			name: "avatar not found",
			body: validEvent,
			repo: &fakeRepo{
				findByIDFn: func(context.Context, uuid.UUID) (*avatar.Avatar, error) {
					return nil, avatar.ErrNotFound
				},
			},
			wantErr:       true,
			wantPermanent: true,
		},
		{
			name: "already completed",
			body: validEvent,
			repo: &fakeRepo{
				findByIDFn: func(context.Context, uuid.UUID) (*avatar.Avatar, error) {
					return &avatar.Avatar{
						ID:               avatarID,
						S3Key:            "key",
						ProcessingStatus: avatar.ProcessingStatusCompleted,
					}, nil
				},
			},
			wantErr:       false,
			wantPermanent: false,
		},
		{
			name: "set processing not found",
			body: validEvent,
			repo: &fakeRepo{
				findByIDFn: func(context.Context, uuid.UUID) (*avatar.Avatar, error) {
					return &avatar.Avatar{
						ID:               avatarID,
						S3Key:            "key",
						ProcessingStatus: avatar.ProcessingStatusPending,
					}, nil
				},
				updateProcessingFn: func(context.Context, uuid.UUID, string, map[string]string) error {
					return avatar.ErrNotFound
				},
			},
			wantErr:       true,
			wantPermanent: true,
		},
		{
			name: "decode error -> failed",
			body: validEvent,
			repo: &fakeRepo{
				findByIDFn: func(context.Context, uuid.UUID) (*avatar.Avatar, error) {
					return &avatar.Avatar{
						ID:               avatarID,
						S3Key:            "key",
						ProcessingStatus: avatar.ProcessingStatusPending,
					}, nil
				},
			},
			s3: &fakeS3{
				getObjectFn: func(context.Context, string) (io.ReadCloser, error) {
					return io.NopCloser(bytes.NewReader([]byte("not an image"))), nil
				},
			},
			wantErr:       true,
			wantPermanent: true,
			wantStatuses:  []string{avatar.ProcessingStatusProcessing, avatar.ProcessingStatusFailed},
		},
		{
			name: "s3 NoSuchKey -> failed",
			body: validEvent,
			repo: &fakeRepo{
				findByIDFn: func(context.Context, uuid.UUID) (*avatar.Avatar, error) {
					return &avatar.Avatar{
						ID:               avatarID,
						S3Key:            "key",
						ProcessingStatus: avatar.ProcessingStatusPending,
					}, nil
				},
			},
			s3: &fakeS3{
				getObjectFn: func(context.Context, string) (io.ReadCloser, error) {
					return nil, minio.ErrorResponse{Code: "NoSuchKey"}
				},
			},
			wantErr:       true,
			wantPermanent: true,
			wantStatuses:  []string{avatar.ProcessingStatusProcessing, avatar.ProcessingStatusFailed},
		},
		{
			name: "temporary db error",
			body: validEvent,
			repo: &fakeRepo{
				findByIDFn: func(context.Context, uuid.UUID) (*avatar.Avatar, error) {
					return nil, errors.New("db down")
				},
			},
			wantErr:       true,
			wantPermanent: false,
		},
		{
			name: "temporary s3 error",
			body: validEvent,
			repo: &fakeRepo{
				findByIDFn: func(context.Context, uuid.UUID) (*avatar.Avatar, error) {
					return &avatar.Avatar{
						ID:               avatarID,
						S3Key:            "key",
						ProcessingStatus: avatar.ProcessingStatusPending,
					}, nil
				},
			},
			s3: &fakeS3{
				getObjectFn: func(context.Context, string) (io.ReadCloser, error) {
					return nil, errors.New("s3 down")
				},
			},
			wantErr:       true,
			wantPermanent: false,
		},
		{
			name: "put thumb temporary error",
			body: validEvent,
			repo: &fakeRepo{
				findByIDFn: func(context.Context, uuid.UUID) (*avatar.Avatar, error) {
					return &avatar.Avatar{
						ID:               avatarID,
						S3Key:            "key",
						ProcessingStatus: avatar.ProcessingStatusPending,
					}, nil
				},
			},
			s3: &fakeS3{
				getObjectFn: func(context.Context, string) (io.ReadCloser, error) {
					return io.NopCloser(bytes.NewReader(validJPEG)), nil
				},
				putObjectFn: func(context.Context, string, int64, io.Reader, string) error {
					return errors.New("s3 down")
				},
			},
			wantErr:       true,
			wantPermanent: false,
		},
		{
			name: "ok",
			body: validEvent,
			repo: &fakeRepo{
				findByIDFn: func(context.Context, uuid.UUID) (*avatar.Avatar, error) {
					return &avatar.Avatar{
						ID:               avatarID,
						S3Key:            "key",
						ProcessingStatus: avatar.ProcessingStatusPending,
					}, nil
				},
			},
			s3: &fakeS3{
				getObjectFn: func(context.Context, string) (io.ReadCloser, error) {
					return io.NopCloser(bytes.NewReader(validJPEG)), nil
				},
				putObjectFn: func(context.Context, string, int64, io.Reader, string) error {
					return nil
				},
			},
			wantErr:       false,
			wantPermanent: false,
			wantStatuses:  []string{avatar.ProcessingStatusProcessing, avatar.ProcessingStatusCompleted},
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := New(tt.repo, tt.s3, logger)
			err := w.HandleUploadEvent(context.Background(), tt.body)

			if tt.wantErr {
				require.Error(t, err)
				require.Equal(t, tt.wantPermanent, errors.Is(err, broker.ErrPermanent),
					"wantPermanent=%v, err=%v", tt.wantPermanent, err)
			} else {
				require.NoError(t, err)
			}

			if tt.wantStatuses != nil {
				require.Equal(t, tt.wantStatuses, tt.repo.statuses)
			}
		})
	}
}

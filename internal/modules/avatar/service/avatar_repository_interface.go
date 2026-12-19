package avatarservice

//go:generate mockgen -destination=mocks/mock_repository.go -package=mocks github.com/al-tokarev/gophprofile/internal/modules/avatar/service AvatarRepository

import (
	"context"

	"github.com/al-tokarev/gophprofile/internal/modules/avatar"
	"github.com/google/uuid"
)

type AvatarRepository interface {
	Create(ctx context.Context, avatar *avatar.Avatar) (*avatar.Avatar, error)
	FindAll(ctx context.Context, userID string) ([]avatar.Avatar, error)
	FindByID(ctx context.Context, id uuid.UUID) (*avatar.Avatar, error)
	FindByUserID(ctx context.Context, userID string) (*avatar.Avatar, error)
	DeleteByID(ctx context.Context, id uuid.UUID, userID string) (*avatar.Avatar, error)
	DeleteByUserID(ctx context.Context, userID string) (*avatar.Avatar, error)
	UpdateProcessingStatus(ctx context.Context, id uuid.UUID, status string, thumbs map[string]string) error
}

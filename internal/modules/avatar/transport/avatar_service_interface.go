package avatartransport

import (
	"context"
	"io"

	"github.com/al-tokarev/gophprofile/internal/modules/avatar"
	avatardto "github.com/al-tokarev/gophprofile/internal/modules/avatar/dto"
	"github.com/google/uuid"
)

type AvatarService interface {
	Create(ctx context.Context, in avatardto.UploadInput) (*avatar.Avatar, error)
	GetMetaByID(ctx context.Context, id uuid.UUID) (*avatar.Avatar, error)
	GetFileByID(ctx context.Context, id uuid.UUID) (io.ReadCloser, string, error)
	GetFileByUserID(ctx context.Context, userID string) (io.ReadCloser, string, error)
	GetList(ctx context.Context, userID string) ([]avatar.Avatar, error)
	DeleteByID(ctx context.Context, id uuid.UUID, userID string) (*avatar.Avatar, error)
	DeleteByUserID(ctx context.Context, userID string) (*avatar.Avatar, error)
}

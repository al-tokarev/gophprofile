package broker

import "github.com/google/uuid"

// AvatarUploadEvent — событие о загрузке оригинала в S3
type AvatarUploadEvent struct {
	AvatarID uuid.UUID `json:"avatar_id"`
	UserID   string    `json:"user_id"`
	S3Key    string    `json:"s3_key"`
}

// AvatarDeleteEvent — событие об удалении аватарки
type AvatarDeleteEvent struct {
	AvatarID uuid.UUID `json:"avatar_id"`
	S3Keys   []string  `json:"s3_keys"`
}

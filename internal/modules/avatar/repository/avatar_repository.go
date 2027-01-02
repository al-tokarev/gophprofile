package avatarrepository

import (
	"context"
	"errors"
	"fmt"

	"github.com/al-tokarev/gophprofile/internal/modules/avatar"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("gophprofile-repository")

type AvatarRepository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *AvatarRepository {
	return &AvatarRepository{
		db: db,
	}
}

func (repo *AvatarRepository) Create(ctx context.Context, avatar *avatar.Avatar) (*avatar.Avatar, error) {
	ctx, span := tracer.Start(ctx, "db.create_avatar",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "INSERT"),
			attribute.String("avatar.user_id", avatar.UserID),
		),
	)
	defer span.End()

	query := `
		INSERT INTO avatars 
		(id, user_id, file_name, mime_type, size_bytes, s3_key, upload_status) 
		VALUES ($1, $2, $3, $4, $5, $6, $7) 
		RETURNING 
		thumbnail_s3_keys, processing_status, created_at, updated_at, deleted_at
	`

	err := repo.db.QueryRow(ctx, query, avatar.ID, avatar.UserID, avatar.FileName, avatar.MimeType, avatar.SizeBytes, avatar.S3Key, avatar.UploadStatus).Scan(&avatar.ThumbnailS3Keys, &avatar.ProcessingStatus, &avatar.CreatedAt, &avatar.UpdatedAt, &avatar.DeletedAt)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, fmt.Errorf("create avatar row: %w", err)
	}

	return avatar, nil
}

func (repo *AvatarRepository) FindAll(ctx context.Context, userID string) ([]avatar.Avatar, error) {
	ctx, span := tracer.Start(ctx, "db.find_all_avatars",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "SELECT"),
			attribute.String("avatar.user_id", userID),
		),
	)
	defer span.End()

	query := `
		SELECT 
			id, file_name, mime_type, size_bytes, s3_key, thumbnail_s3_keys, 
			upload_status, processing_status, created_at, updated_at, deleted_at 
		FROM avatars 
		WHERE user_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC, id DESC
	`

	rows, err := repo.db.Query(ctx, query, userID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, fmt.Errorf("find list: %w", err)
	}
	defer rows.Close()

	list := make([]avatar.Avatar, 0)
	for rows.Next() {
		var ava avatar.Avatar
		err := rows.Scan(
			&ava.ID, &ava.FileName, &ava.MimeType, &ava.SizeBytes, &ava.S3Key, &ava.ThumbnailS3Keys,
			&ava.UploadStatus, &ava.ProcessingStatus, &ava.CreatedAt, &ava.UpdatedAt, &ava.DeletedAt,
		)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return nil, fmt.Errorf("scan row: %w", err)
		}
		list = append(list, ava)
	}

	if rows.Err() != nil {
		span.RecordError(rows.Err())
		span.SetStatus(codes.Error, rows.Err().Error())
		return nil, fmt.Errorf("rows list: %w", rows.Err())
	}

	return list, nil
}

func (repo *AvatarRepository) FindByID(ctx context.Context, id uuid.UUID) (*avatar.Avatar, error) {
	ctx, span := tracer.Start(ctx, "db.find_avatar_by_id",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "SELECT"),
			attribute.String("avatar.id", id.String()),
		),
	)
	defer span.End()

	query := `
		SELECT 
			user_id, file_name, mime_type, size_bytes, s3_key, thumbnail_s3_keys, 
			upload_status, processing_status, created_at, updated_at, deleted_at 
		FROM avatars 
		WHERE id = $1 AND deleted_at IS NULL
	`

	a := &avatar.Avatar{
		ID: id,
	}

	err := repo.db.QueryRow(ctx, query, id).Scan(&a.UserID, &a.FileName, &a.MimeType, &a.SizeBytes, &a.S3Key, &a.ThumbnailS3Keys, &a.UploadStatus, &a.ProcessingStatus, &a.CreatedAt, &a.UpdatedAt, &a.DeletedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, avatar.ErrNotFound
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, fmt.Errorf("get avatar row: %w", err)
	}

	return a, nil
}

func (repo *AvatarRepository) FindByUserID(ctx context.Context, userID string) (*avatar.Avatar, error) {
	ctx, span := tracer.Start(ctx, "db.find_avatar_by_user_id",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "SELECT"),
			attribute.String("avatar.user_id", userID),
		),
	)
	defer span.End()

	query := `
		SELECT 
			id, file_name, mime_type, size_bytes, s3_key, thumbnail_s3_keys, 
			upload_status, processing_status, created_at, updated_at, deleted_at 
		FROM avatars 
		WHERE user_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC, id DESC
		LIMIT 1
	`

	a := &avatar.Avatar{
		UserID: userID,
	}

	err := repo.db.QueryRow(ctx, query, userID).Scan(&a.ID, &a.FileName, &a.MimeType, &a.SizeBytes, &a.S3Key, &a.ThumbnailS3Keys, &a.UploadStatus, &a.ProcessingStatus, &a.CreatedAt, &a.UpdatedAt, &a.DeletedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, avatar.ErrNotFound
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, fmt.Errorf("get avatar row: %w", err)
	}

	return a, nil
}

func (repo *AvatarRepository) DeleteByID(ctx context.Context, id uuid.UUID, userID string) (*avatar.Avatar, error) {
	ctx, span := tracer.Start(ctx, "db.delete_avatar_by_id",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "UPDATE"),
			attribute.String("avatar.id", id.String()),
			attribute.String("avatar.user_id", userID),
		),
	)
	defer span.End()

	query := `
		UPDATE avatars
		SET deleted_at = now(), updated_at = now()
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
		RETURNING file_name, mime_type, size_bytes, s3_key, thumbnail_s3_keys, upload_status, processing_status, created_at, updated_at, deleted_at
	`

	a := &avatar.Avatar{
		ID:     id,
		UserID: userID,
	}

	err := repo.db.QueryRow(ctx, query, id, userID).Scan(&a.FileName, &a.MimeType, &a.SizeBytes, &a.S3Key, &a.ThumbnailS3Keys, &a.UploadStatus, &a.ProcessingStatus, &a.CreatedAt, &a.UpdatedAt, &a.DeletedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, avatar.ErrNotFound
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, fmt.Errorf("delete avatar: %w", err)
	}

	return a, nil
}

func (repo *AvatarRepository) DeleteByUserID(ctx context.Context, userID string) (*avatar.Avatar, error) {
	ctx, span := tracer.Start(ctx, "db.delete_avatar_by_user_id",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "UPDATE"),
			attribute.String("avatar.user_id", userID),
		),
	)
	defer span.End()

	query := `
		UPDATE avatars
		SET deleted_at = now(), updated_at = now()
		WHERE id = (
			SELECT id FROM avatars
			WHERE user_id = $1 AND deleted_at IS NULL
			ORDER BY created_at DESC, id DESC
			LIMIT 1
		)
		RETURNING id, file_name, mime_type, size_bytes, s3_key, thumbnail_s3_keys, upload_status, processing_status, created_at, updated_at, deleted_at
	`

	a := &avatar.Avatar{
		UserID: userID,
	}

	err := repo.db.QueryRow(ctx, query, userID).Scan(&a.ID, &a.FileName, &a.MimeType, &a.SizeBytes, &a.S3Key, &a.ThumbnailS3Keys, &a.UploadStatus, &a.ProcessingStatus, &a.CreatedAt, &a.UpdatedAt, &a.DeletedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, avatar.ErrNotFound
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, fmt.Errorf("delete avatar: %w", err)
	}

	return a, nil
}

func (repo *AvatarRepository) UpdateProcessingStatus(
	ctx context.Context,
	id uuid.UUID,
	status string,
	thumbs map[string]string,
) error {
	ctx, span := tracer.Start(ctx, "db.update_processing_status",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "UPDATE"),
			attribute.String("avatar.id", id.String()),
			attribute.String("avatar.status", status),
		),
	)
	defer span.End()

	query := `
		UPDATE avatars
		SET processing_status = $1,
		    thumbnail_s3_keys = COALESCE($2, thumbnail_s3_keys),
		    updated_at = now()
		WHERE id = $3 AND deleted_at IS NULL
	`

	tag, err := repo.db.Exec(ctx, query, status, thumbs, id)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return fmt.Errorf("update processing status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return avatar.ErrNotFound
	}

	return nil
}

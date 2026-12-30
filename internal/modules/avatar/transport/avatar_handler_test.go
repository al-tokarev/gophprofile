package avatartransport

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/al-tokarev/gophprofile/internal/modules/avatar"
	avatarservice "github.com/al-tokarev/gophprofile/internal/modules/avatar/service"
	"github.com/al-tokarev/gophprofile/internal/modules/avatar/service/mocks"
	"github.com/al-tokarev/gophprofile/internal/observability/metrics"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func newHandler(t *testing.T) (*AvatarHandler, *mocks.MockAvatarRepository, *mocks.MockS3Manager, *mocks.MockEventPublisher) {
	t.Helper()
	ctrl := gomock.NewController(t)
	mockRepo := mocks.NewMockAvatarRepository(ctrl)
	mockS3 := mocks.NewMockS3Manager(ctrl)
	mockPub := mocks.NewMockEventPublisher(ctrl)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	mtrcs, err := metrics.InitMetrics("test")
	require.NoError(t, err)

	svc := avatarservice.NewService(mockRepo, mockS3, mockPub, mtrcs, logger)
	h := NewHandler(svc, 10<<20, logger)
	return h, mockRepo, mockS3, mockPub
}

func serve(route string, handler http.HandlerFunc, method, path, body string, userID string) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	r.Method(method, route, handler)

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// buildMultipart собирает multipart/form-data с полем "image".
func buildMultipart(t *testing.T, field, filename, contentType string, content []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="` + field + `"; filename="` + filename + `"`},
		"Content-Type":        {contentType},
	})
	require.NoError(t, err)
	_, err = fw.Write(content)
	require.NoError(t, err)
	require.NoError(t, mw.Close())
	return &buf, mw.FormDataContentType()
}

func TestCreate(t *testing.T) {
	userID := "user1"
	content := []byte("fake image bytes")

	tests := []struct {
		name       string
		userID     string
		field      string
		setup      func(*mocks.MockAvatarRepository, *mocks.MockS3Manager, *mocks.MockEventPublisher)
		wantStatus int
	}{
		{
			name: "ok", userID: userID, field: "image",
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				s3.EXPECT().PutObject(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
				repo.EXPECT().Create(gomock.Any(), gomock.Any()).
					DoAndReturn(func(_ context.Context, a *avatar.Avatar) (*avatar.Avatar, error) {
						return a, nil
					})
				pub.EXPECT().Publish(gomock.Any(), "avatar.uploaded", gomock.Any()).Return(nil)
			},
			wantStatus: http.StatusCreated,
		},
		{
			name: "no user id", userID: "", field: "image",
			wantStatus: http.StatusForbidden,
		},
		{
			name: "no file field", userID: userID, field: "wrongfield",
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "put object error", userID: userID, field: "image",
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				s3.EXPECT().PutObject(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errors.New("boom"))
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, repo, s3, pub := newHandler(t)
			if tt.setup != nil {
				tt.setup(repo, s3, pub)
			}

			body, ct := buildMultipart(t, tt.field, "photo.jpg", "image/jpeg", content)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/avatars", body)
			req.Header.Set("Content-Type", ct)
			if tt.userID != "" {
				req.Header.Set("X-User-ID", tt.userID)
			}
			w := httptest.NewRecorder()
			h.Create(w, req)

			require.Equal(t, tt.wantStatus, w.Code, "body: %s", w.Body.String())
		})
	}
}

func TestGetByID(t *testing.T) {
	avatarID := uuid.New()
	fileContent := []byte("image data")

	tests := []struct {
		name       string
		pathID     string
		setup      func(*mocks.MockAvatarRepository, *mocks.MockS3Manager, *mocks.MockEventPublisher)
		wantStatus int
	}{
		{
			name: "ok", pathID: avatarID.String(),
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().FindByID(gomock.Any(), avatarID).
					Return(&avatar.Avatar{ID: avatarID, S3Key: "key", MimeType: "image/jpeg"}, nil)
				s3.EXPECT().GetObject(gomock.Any(), "key").
					Return(io.NopCloser(bytes.NewReader(fileContent)), nil)
			},
			wantStatus: http.StatusOK,
		},
		{name: "bad id", pathID: "not-a-uuid", wantStatus: http.StatusBadRequest},
		{
			name: "not found", pathID: avatarID.String(),
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().FindByID(gomock.Any(), avatarID).Return(nil, avatar.ErrNotFound)
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "s3 error", pathID: avatarID.String(),
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().FindByID(gomock.Any(), avatarID).
					Return(&avatar.Avatar{ID: avatarID, S3Key: "key", MimeType: "image/jpeg"}, nil)
				s3.EXPECT().GetObject(gomock.Any(), "key").Return(nil, errors.New("boom"))
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, repo, s3, pub := newHandler(t)
			if tt.setup != nil {
				tt.setup(repo, s3, pub)
			}
			w := serve("/api/v1/avatars/{avatar_id}", h.GetByID, http.MethodGet, "/api/v1/avatars/"+tt.pathID, "", "")
			require.Equal(t, tt.wantStatus, w.Code, "body: %s", w.Body.String())
		})
	}
}

func TestGetByUserID(t *testing.T) {
	userID := "user1"
	fileContent := []byte("image data")

	tests := []struct {
		name       string
		pathUserID string
		setup      func(*mocks.MockAvatarRepository, *mocks.MockS3Manager, *mocks.MockEventPublisher)
		wantStatus int
	}{
		{
			name: "ok", pathUserID: userID,
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().FindByUserID(gomock.Any(), userID).
					Return(&avatar.Avatar{UserID: userID, S3Key: "key", MimeType: "image/jpeg"}, nil)
				s3.EXPECT().GetObject(gomock.Any(), "key").
					Return(io.NopCloser(bytes.NewReader(fileContent)), nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "not found", pathUserID: userID,
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().FindByUserID(gomock.Any(), userID).Return(nil, avatar.ErrNotFound)
			},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, repo, s3, pub := newHandler(t)
			if tt.setup != nil {
				tt.setup(repo, s3, pub)
			}
			w := serve("/api/v1/users/{user_id}/avatar", h.GetByUserID, http.MethodGet, "/api/v1/users/"+tt.pathUserID+"/avatar", "", "")
			require.Equal(t, tt.wantStatus, w.Code, "body: %s", w.Body.String())
		})
	}
}

func TestGetMetaData(t *testing.T) {
	avatarID := uuid.New()

	tests := []struct {
		name       string
		pathID     string
		setup      func(*mocks.MockAvatarRepository, *mocks.MockS3Manager, *mocks.MockEventPublisher)
		wantStatus int
	}{
		{
			name: "ok", pathID: avatarID.String(),
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().FindByID(gomock.Any(), avatarID).
					Return(&avatar.Avatar{ID: avatarID, UserID: "user1", FileName: "photo.jpg"}, nil)
			},
			wantStatus: http.StatusOK,
		},
		{name: "bad id", pathID: "bad", wantStatus: http.StatusBadRequest},
		{
			name: "not found", pathID: avatarID.String(),
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().FindByID(gomock.Any(), avatarID).Return(nil, avatar.ErrNotFound)
			},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, repo, s3, pub := newHandler(t)
			if tt.setup != nil {
				tt.setup(repo, s3, pub)
			}
			w := serve("/api/v1/avatars/{avatar_id}/metadata", h.GetMetaData, http.MethodGet, "/api/v1/avatars/"+tt.pathID+"/metadata", "", "")
			require.Equal(t, tt.wantStatus, w.Code, "body: %s", w.Body.String())
		})
	}
}

func TestGetList(t *testing.T) {
	userID := "user1"

	tests := []struct {
		name       string
		pathUserID string
		setup      func(*mocks.MockAvatarRepository, *mocks.MockS3Manager, *mocks.MockEventPublisher)
		wantStatus int
	}{
		{
			name: "ok", pathUserID: userID,
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().FindAll(gomock.Any(), userID).
					Return([]avatar.Avatar{{ID: uuid.New(), UserID: userID}}, nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "empty list", pathUserID: userID,
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().FindAll(gomock.Any(), userID).Return([]avatar.Avatar{}, nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "repo error", pathUserID: userID,
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().FindAll(gomock.Any(), userID).Return(nil, errors.New("boom"))
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, repo, s3, pub := newHandler(t)
			if tt.setup != nil {
				tt.setup(repo, s3, pub)
			}
			w := serve("/api/v1/users/{user_id}/avatars", h.GetList, http.MethodGet, "/api/v1/users/"+tt.pathUserID+"/avatars", "", "")
			require.Equal(t, tt.wantStatus, w.Code, "body: %s", w.Body.String())
		})
	}
}

func TestDeleteByID(t *testing.T) {
	avatarID := uuid.New()
	userID := "user1"

	tests := []struct {
		name       string
		pathID     string
		headerUser string
		setup      func(*mocks.MockAvatarRepository, *mocks.MockS3Manager, *mocks.MockEventPublisher)
		wantStatus int
	}{
		{
			name: "ok", pathID: avatarID.String(), headerUser: userID,
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().DeleteByID(gomock.Any(), avatarID, userID).
					Return(&avatar.Avatar{ID: avatarID, S3Key: "key", ThumbnailS3Keys: map[string]string{"100x100": "t1"}}, nil)
				pub.EXPECT().Publish(gomock.Any(), "avatar.delete", gomock.Any()).Return(nil)
			},
			wantStatus: http.StatusNoContent,
		},
		{name: "no user", pathID: avatarID.String(), headerUser: "", wantStatus: http.StatusForbidden},
		{name: "bad id", pathID: "bad", headerUser: userID, wantStatus: http.StatusBadRequest},
		{
			name: "not found", pathID: avatarID.String(), headerUser: userID,
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().DeleteByID(gomock.Any(), avatarID, userID).Return(nil, avatar.ErrNotFound)
			},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, repo, s3, pub := newHandler(t)
			if tt.setup != nil {
				tt.setup(repo, s3, pub)
			}
			w := serve("/api/v1/avatars/{avatar_id}", h.DeleteByID, http.MethodDelete, "/api/v1/avatars/"+tt.pathID, "", tt.headerUser)
			require.Equal(t, tt.wantStatus, w.Code, "body: %s", w.Body.String())
		})
	}
}

func TestDeleteByUserID(t *testing.T) {
	userID := "user1"

	tests := []struct {
		name       string
		pathUserID string
		headerUser string
		setup      func(*mocks.MockAvatarRepository, *mocks.MockS3Manager, *mocks.MockEventPublisher)
		wantStatus int
	}{
		{
			name: "ok", pathUserID: userID, headerUser: userID,
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().DeleteByUserID(gomock.Any(), userID).
					Return(&avatar.Avatar{UserID: userID, S3Key: "key"}, nil)
				pub.EXPECT().Publish(gomock.Any(), "avatar.delete", gomock.Any()).Return(nil)
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name: "not found", pathUserID: userID, headerUser: userID,
			setup: func(repo *mocks.MockAvatarRepository, s3 *mocks.MockS3Manager, pub *mocks.MockEventPublisher) {
				repo.EXPECT().DeleteByUserID(gomock.Any(), userID).Return(nil, avatar.ErrNotFound)
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "no user id", pathUserID: userID, headerUser: "",
			wantStatus: http.StatusForbidden,
		},
		{
			name: "wrong user id", pathUserID: userID, headerUser: "other",
			wantStatus: http.StatusForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, repo, s3, pub := newHandler(t)
			if tt.setup != nil {
				tt.setup(repo, s3, pub)
			}
			w := serve("/api/v1/users/{user_id}/avatar", h.DeleteByUserID, http.MethodDelete,
				"/api/v1/users/"+tt.pathUserID+"/avatar", "", tt.headerUser)
			require.Equal(t, tt.wantStatus, w.Code, "body: %s", w.Body.String())
		})
	}
}

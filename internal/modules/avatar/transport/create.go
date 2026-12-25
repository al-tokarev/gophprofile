package avatartransport

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	avatardto "github.com/al-tokarev/gophprofile/internal/modules/avatar/dto"
	"github.com/al-tokarev/gophprofile/internal/transport"
)

func (h *AvatarHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		slog.DebugContext(r.Context(), "upload: missing user id")
		transport.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error":   "Forbidden",
			"details": "X-User-ID header is required",
		})
		return
	}

	maxBody := h.maxUploadSize + 1<<20

	if r.ContentLength > maxBody {
		transport.RespondJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
			"error":    "file too large",
			"max_size": h.maxUploadSize,
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBody)

	if err := r.ParseMultipartForm(h.maxUploadSize); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			transport.RespondJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
				"error":    "file too large",
				"max_size": h.maxUploadSize,
			})
			return
		}
		transport.RespondJSON(w, http.StatusBadRequest, map[string]any{
			"error": "invalid multipart form",
		})
		return
	}

	file, header, err := r.FormFile("image")
	if err != nil {
		slog.DebugContext(r.Context(), "upload: form file missing", "user_id", userID, "error", err)
		transport.RespondJSON(w, http.StatusBadRequest, map[string]any{
			"error": "file field is required",
		})
		return
	}
	defer file.Close()

	if header.Size > h.maxUploadSize {
		transport.RespondJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
			"error":    "file too large",
			"max_size": h.maxUploadSize,
		})
		return
	}

	uploadInput := avatardto.UploadInput{
		UserID:   userID,
		FileName: header.Filename,
		MimeType: header.Header.Get("Content-Type"),
		Size:     header.Size,
		Content:  file,
	}

	avatar, err := h.s.Create(r.Context(), uploadInput)
	if err != nil {
		slog.ErrorContext(r.Context(), "upload: create failed", "user_id", userID, "error", err)
		transport.RespondJSON(w, http.StatusInternalServerError, map[string]any{
			"error": "internal error",
		})
		return
	}

	transport.RespondJSON(w, http.StatusCreated, avatar)
}

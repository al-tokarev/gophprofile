package avatartransport

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/al-tokarev/gophprofile/internal/modules/avatar"
	"github.com/al-tokarev/gophprofile/internal/transport"
	"github.com/go-chi/chi/v5"
)

func (h *AvatarHandler) GetByUserID(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "user_id")
	if strings.TrimSpace(userID) == "" {
		transport.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "Bad request",
			"details": "Incorrect user id",
		})
		return
	}

	body, contentType, err := h.s.GetFileByUserID(r.Context(), userID)
	if err != nil {
		if errors.Is(err, avatar.ErrNotFound) {
			transport.RespondJSON(w, http.StatusNotFound, map[string]string{
				"error": "Not found",
			})
			return
		}
		transport.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Internal error",
		})
		return
	}
	defer body.Close()

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "max-age=86400")

	if _, err := io.Copy(w, body); err != nil {
		slog.ErrorContext(r.Context(), "copy file to response", "error", err)
	}
}

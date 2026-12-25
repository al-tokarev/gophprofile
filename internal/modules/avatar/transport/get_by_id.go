package avatartransport

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/al-tokarev/gophprofile/internal/modules/avatar"
	"github.com/al-tokarev/gophprofile/internal/transport"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *AvatarHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "avatar_id"))
	if err != nil {
		transport.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "Bad request",
			"details": "Incorrect id",
		})
		return
	}

	body, contentType, err := h.s.GetFileByID(r.Context(), id)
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

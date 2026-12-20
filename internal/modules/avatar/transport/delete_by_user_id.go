package avatartransport

import (
	"errors"
	"net/http"
	"strings"

	"github.com/al-tokarev/gophprofile/internal/modules/avatar"
	"github.com/al-tokarev/gophprofile/internal/transport"
	"github.com/go-chi/chi/v5"
)

func (h *AvatarHandler) DeleteByUserID(w http.ResponseWriter, r *http.Request) {
	headerUserID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if headerUserID == "" {
		transport.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error":   "Forbidden",
			"details": "X-User-ID header is required",
		})
		return
	}

	userID := chi.URLParam(r, "user_id")
	if strings.TrimSpace(userID) == "" {
		transport.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "Bad request",
			"details": "Incorrect user id",
		})
		return
	}

	if headerUserID != userID {
		transport.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error":   "Forbidden",
			"details": "You can only delete your own avatars",
		})
		return
	}

	_, err := h.s.DeleteByUserID(r.Context(), userID)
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

	w.WriteHeader(http.StatusNoContent)
}

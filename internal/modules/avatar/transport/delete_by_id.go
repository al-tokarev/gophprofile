package avatartransport

import (
	"errors"
	"net/http"
	"strings"

	"github.com/al-tokarev/gophprofile/internal/modules/avatar"
	"github.com/al-tokarev/gophprofile/internal/transport"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *AvatarHandler) DeleteByID(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		transport.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error":   "Forbidden",
			"details": "You can only delete your own avatars",
		})
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "avatar_id"))
	if err != nil {
		transport.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "Bad request",
			"details": "Incorrect id",
		})
		return
	}

	_, err = h.s.DeleteByID(r.Context(), id, userID)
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

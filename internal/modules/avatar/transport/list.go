package avatartransport

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/al-tokarev/gophprofile/internal/transport"
	"github.com/go-chi/chi/v5"
)

func (h *AvatarHandler) GetList(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "user_id")
	if strings.TrimSpace(userID) == "" {
		transport.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "Bad request",
			"details": "Incorrect user id",
		})
		return
	}

	list, err := h.s.GetList(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "get list", "user id", userID, "error", err)
		transport.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Internal error",
		})
		return
	}

	transport.RespondJSON(w, http.StatusOK, list)
}

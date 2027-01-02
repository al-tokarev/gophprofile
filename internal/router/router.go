package router

import (
	"log/slog"
	"net/http"

	"github.com/al-tokarev/gophprofile/internal/handler"
	"github.com/al-tokarev/gophprofile/internal/middleware"
	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// NewRouter возвращает необходимый handler по полученному маршруту
func NewRouter(h *handler.Handler, logger *slog.Logger) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.WithLogging(logger))

	r.Get("/web/upload", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "web/static/index.html")
	})
	r.Post("/api/v1/avatars", h.Avatar.Create)
	r.Get("/api/v1/avatars/{avatar_id}", h.Avatar.GetByID)
	r.Get("/api/v1/users/{user_id}/avatar", h.Avatar.GetByUserID)
	r.Get("/api/v1/avatars/{avatar_id}/metadata", h.Avatar.GetMetaData)
	r.Get("/api/v1/users/{user_id}/avatars", h.Avatar.GetList)
	r.Delete("/api/v1/avatars/{avatar_id}", h.Avatar.DeleteByID)
	r.Delete("/api/v1/users/{user_id}/avatar", h.Avatar.DeleteByUserID)

	r.Get("/health", h.Health.Check)

	return otelhttp.NewHandler(r, "gophprofile-server",
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			if r.Pattern != "" {
				return r.Method + " " + r.Pattern
			}
			return r.Method + " " + r.URL.Path
		}),
	)
}

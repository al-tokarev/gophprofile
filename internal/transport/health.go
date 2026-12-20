package transport

import (
	"context"
	"net/http"
	"time"
)

type HealthChecker interface {
	Ping(ctx context.Context) error
}

type HealthHandler struct {
	db HealthChecker
	s3 HealthChecker
	mq HealthChecker
}

func NewHealthHandler(db, s3, mq HealthChecker) *HealthHandler {
	return &HealthHandler{db: db, s3: s3, mq: mq}
}

type healthResponse struct {
	Status   string            `json:"status"`
	Services map[string]string `json:"services"`
}

func (h *HealthHandler) Check(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	resp := healthResponse{
		Status:   "ok",
		Services: make(map[string]string),
	}
	allOK := true

	if err := h.db.Ping(ctx); err != nil {
		resp.Services["postgres"] = "down: " + err.Error()
		allOK = false
	} else {
		resp.Services["postgres"] = "up"
	}

	if err := h.s3.Ping(ctx); err != nil {
		resp.Services["s3"] = "down: " + err.Error()
		allOK = false
	} else {
		resp.Services["s3"] = "up"
	}

	if err := h.mq.Ping(ctx); err != nil {
		resp.Services["rabbitmq"] = "down: " + err.Error()
		allOK = false
	} else {
		resp.Services["rabbitmq"] = "up"
	}

	status := http.StatusOK
	if !allOK {
		resp.Status = "degraded"
		status = http.StatusServiceUnavailable
	}
	RespondJSON(w, status, resp)
}

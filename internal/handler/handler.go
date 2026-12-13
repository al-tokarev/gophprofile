package handler

import (
	avatartransport "github.com/al-tokarev/gophprofile/internal/modules/avatar/transport"
	"github.com/al-tokarev/gophprofile/internal/transport"
)

// Handler собирает HTTP хендлеры для всех модулей
// Не содержит логики, используется как точка сбора
type Handler struct {
	Avatar *avatartransport.AvatarHandler
	Health *transport.HealthHandler
}

// NewHandler создаёт агрегатор хендлеров для передачи в роутер
func NewHandler(
	a *avatartransport.AvatarHandler,
	h *transport.HealthHandler,
) *Handler {
	return &Handler{
		Avatar: a,
		Health: h,
	}
}

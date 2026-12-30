package avatartransport

import "log/slog"

type AvatarHandler struct {
	s             AvatarService
	maxUploadSize int64
	logger        *slog.Logger
}

func NewHandler(s AvatarService, maxUploadSize int64, logger *slog.Logger) *AvatarHandler {
	return &AvatarHandler{
		s:             s,
		maxUploadSize: maxUploadSize,
		logger:        logger,
	}
}

package avatartransport

import "go.uber.org/zap"

type AvatarHandler struct {
	s             AvatarService
	l             *zap.SugaredLogger
	maxUploadSize int64
}

func NewHandler(s AvatarService, l *zap.SugaredLogger, maxUploadSize int64) *AvatarHandler {
	return &AvatarHandler{
		s:             s,
		l:             l,
		maxUploadSize: maxUploadSize,
	}
}

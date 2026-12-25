package avatartransport

type AvatarHandler struct {
	s             AvatarService
	maxUploadSize int64
}

func NewHandler(s AvatarService, maxUploadSize int64) *AvatarHandler {
	return &AvatarHandler{
		s:             s,
		maxUploadSize: maxUploadSize,
	}
}

package avatardto

import "io"

type UploadInput struct {
	UserID   string
	FileName string
	MimeType string
	Size     int64
	Content  io.Reader
}

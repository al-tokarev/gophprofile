package middleware

import (
	"net/http"
	"time"

	"go.uber.org/zap"
)

type responseData struct {
	status int
	size   int
}

type loggingResponseWriter struct {
	http.ResponseWriter
	responseData responseData
}

// Write добавляет к response writer функционал логирования методом Write
func (r *loggingResponseWriter) Write(b []byte) (int, error) {
	size, err := r.ResponseWriter.Write(b)
	r.responseData.size += size
	return size, err
}

// WriteHeader добавляет к response writer функционал логирования WriteHeader
func (r *loggingResponseWriter) WriteHeader(statusCode int) {
	r.ResponseWriter.WriteHeader(statusCode)
	r.responseData.status = statusCode
}

// WithLogging - middleware для логгирования результатов запросов
func WithLogging(logger *zap.SugaredLogger) func(http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			timeNow := time.Now()

			uri := r.RequestURI
			method := r.Method

			lw := loggingResponseWriter{
				ResponseWriter: w,
				responseData:   responseData{http.StatusOK, 0},
			}

			h.ServeHTTP(&lw, r)

			duration := time.Since(timeNow)
			logger.Infow("Request is finish",
				"uri", uri,
				"method", method,
				"duration", duration,
				"response size", lw.responseData.size,
				"status code", lw.responseData.status,
			)
		})
	}
}

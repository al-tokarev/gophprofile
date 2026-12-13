package transport

import (
	"encoding/json"
	"net/http"
)

// respondJSON отправляет клиенту JSON с произвольным телом.
func RespondJSON(w http.ResponseWriter, statusCode int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if data != nil {
		_ = json.NewEncoder(w).Encode(data)
	}
}

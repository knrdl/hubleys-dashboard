package response

import (
	"encoding/json"
	"net/http"
)

// Problem represents an RFC 7807 problem detail response.
// See: https://www.rfc-editor.org/rfc/rfc7807
type Problem struct {
	Type     string `json:"type,omitempty"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail,omitempty"`
	Instance string `json:"instance,omitempty"`
}

// Error writes an RFC 7807 problem+json response with the given status code
// and detail message. The title is derived from the status code's standard
// text (e.g. "Unauthorized" for 401).
func Error(w http.ResponseWriter, code int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(Problem{
		Type:   "about:blank",
		Title:  http.StatusText(code),
		Status: code,
		Detail: detail,
	})
}

// JSON writes a successful JSON response with the given value.
func JSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

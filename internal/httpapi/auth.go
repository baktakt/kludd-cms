package httpapi

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

func bearerOrQuery(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	if v := r.URL.Query().Get("access_token"); v != "" {
		return v
	}
	return ""
}

func tokenOK(got, want string) bool {
	if want == "" {
		return false
	}
	if len(got) != len(want) {
		// Compare against itself to keep timing closer when lengths differ.
		subtle.ConstantTimeCompare([]byte(want), []byte(want))
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func (s *Server) requireManagement(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !tokenOK(bearerOrQuery(r), s.APIKey) {
			writeError(w, 401, "AccessDenied", "missing or invalid management API key")
			return
		}
		next(w, r)
	}
}

func (s *Server) requireDelivery(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.DeliveryKey != "" && !tokenOK(bearerOrQuery(r), s.DeliveryKey) {
			writeError(w, 401, "AccessDenied", "missing or invalid delivery API key")
			return
		}
		next(w, r)
	}
}

func (s *Server) requirePreview(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !tokenOK(bearerOrQuery(r), s.PreviewKey) {
			writeError(w, 401, "AccessDenied", "missing or invalid preview API key")
			return
		}
		next(w, r)
	}
}

package mcp

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
)

// HTTPTransport implements Streamable HTTP for a single MCP endpoint.
type HTTPTransport struct {
	Server *Server

	mu       sync.Mutex
	sessions map[string]string // session id -> protocol version
}

// NewHTTP wraps srv for Streamable HTTP.
func NewHTTP(srv *Server) *HTTPTransport {
	return &HTTPTransport{Server: srv, sessions: map[string]string{}}
}

func (h *HTTPTransport) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !originOK(r) {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	switch r.Method {
	case http.MethodPost:
		h.handlePOST(w, r)
	case http.MethodGet:
		// This server does not offer a standalone SSE stream.
		w.Header().Set("Allow", "POST, DELETE")
		http.Error(w, "SSE stream not offered", http.StatusMethodNotAllowed)
	case http.MethodDelete:
		h.handleDELETE(w, r)
	default:
		w.Header().Set("Allow", "POST, GET, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *HTTPTransport) handlePOST(w http.ResponseWriter, r *http.Request) {
	if v := r.Header.Get("MCP-Protocol-Version"); v != "" && !protocolSupported(v) {
		http.Error(w, "unsupported MCP-Protocol-Version", http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	var peek Message
	if err := json.Unmarshal(body, &peek); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write(mustJSON(errorMsg(nil, ParseError, "parse error", nil)))
		return
	}

	sessionID := r.Header.Get("Mcp-Session-Id")
	if peek.Method != "initialize" && sessionID != "" {
		h.mu.Lock()
		_, ok := h.sessions[sessionID]
		h.mu.Unlock()
		if !ok {
			http.Error(w, "unknown session", http.StatusNotFound)
			return
		}
	}

	if peek.Method == "" || peek.IsNotification() || (!peek.IsRequest() && peek.Method == "") {
		_ = h.Server.Handle(body)
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if peek.IsNotification() {
		_ = h.Server.Handle(body)
		w.WriteHeader(http.StatusAccepted)
		return
	}

	resp := h.Server.Handle(body)
	if peek.Method == "initialize" {
		sid := newSessionID()
		var parsed Message
		_ = json.Unmarshal(resp, &parsed)
		version := LatestProtocol
		if result, ok := parsed.Result.(map[string]any); ok {
			if v, ok := result["protocolVersion"].(string); ok {
				version = v
			}
		}
		h.mu.Lock()
		h.sessions[sid] = version
		h.mu.Unlock()
		w.Header().Set("Mcp-Session-Id", sid)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(resp)
}

func (h *HTTPTransport) handleDELETE(w http.ResponseWriter, r *http.Request) {
	sid := r.Header.Get("Mcp-Session-Id")
	if sid == "" {
		http.Error(w, "Mcp-Session-Id required", http.StatusBadRequest)
		return
	}
	h.mu.Lock()
	delete(h.sessions, sid)
	h.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func originOK(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	host := r.Host
	if strings.HasPrefix(origin, "http://"+host) || strings.HasPrefix(origin, "https://"+host) {
		return true
	}
	if strings.HasPrefix(origin, "http://localhost") || strings.HasPrefix(origin, "http://127.0.0.1") ||
		strings.HasPrefix(origin, "https://localhost") || strings.HasPrefix(origin, "https://127.0.0.1") {
		return true
	}
	return false
}

func newSessionID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

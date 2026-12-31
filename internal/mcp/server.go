package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/baktakt/kludd-cms/internal/cms"
)

// Server handles MCP JSON-RPC methods.
type Server struct {
	CMS     *cms.Service
	Version string

	initialized bool

	httpOnce sync.Once
	http     *HTTPTransport
}

// ServeHTTP implements Streamable HTTP on the MCP endpoint.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.httpOnce.Do(func() { s.http = NewHTTP(s) })
	s.http.ServeHTTP(w, r)
}

// New returns an MCP server bound to the CMS service.
func New(svc *cms.Service, version string) *Server {
	if version == "" {
		version = "0.1.0"
	}
	return &Server{CMS: svc, Version: version}
}

// Handle processes one JSON-RPC message. A nil response means the input was a
// notification that needs no reply.
func (s *Server) Handle(raw []byte) []byte {
	var msg Message
	if err := json.Unmarshal(raw, &msg); err != nil {
		return mustJSON(errorMsg(nil, ParseError, "parse error", nil))
	}
	if msg.JSONRPC != "" && msg.JSONRPC != JSONRPCVersion {
		return mustJSON(errorMsg(msg.ID, InvalidRequest, "jsonrpc must be 2.0", nil))
	}
	if msg.Method == "" {
		if msg.IsNotification() {
			return nil
		}
		return mustJSON(errorMsg(msg.ID, InvalidRequest, "method is required", nil))
	}
	if msg.IsNotification() {
		s.handleNotification(msg)
		return nil
	}
	resp := s.handleRequest(msg)
	return mustJSON(resp)
}

func (s *Server) handleNotification(msg Message) {
	if msg.Method == "notifications/initialized" {
		s.initialized = true
	}
}

func (s *Server) handleRequest(msg Message) Message {
	switch msg.Method {
	case "initialize":
		return s.initialize(msg)
	case "ping":
		return resultMsg(msg.ID, map[string]any{})
	case "tools/list":
		return resultMsg(msg.ID, map[string]any{"tools": toolList()})
	case "tools/call":
		return s.toolsCall(msg)
	default:
		return errorMsg(msg.ID, MethodNotFound, "method not found: "+msg.Method, nil)
	}
}

type initParams struct {
	ProtocolVersion string `json:"protocolVersion"`
	ClientInfo      struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"clientInfo"`
}

func (s *Server) initialize(msg Message) Message {
	var p initParams
	if len(msg.Params) > 0 {
		_ = json.Unmarshal(msg.Params, &p)
	}
	version := negotiate(p.ProtocolVersion)
	return resultMsg(msg.ID, map[string]any{
		"protocolVersion": version,
		"capabilities": map[string]any{
			"tools": map[string]any{"listChanged": false},
		},
		"serverInfo": map[string]any{
			"name":    ServerName,
			"title":   "kludd-cms",
			"version": s.Version,
		},
		"instructions": "Use the content tools to create content types, entries, and assets. Publish entries before they appear on the delivery API.",
	})
}

type callParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (s *Server) toolsCall(msg Message) Message {
	var p callParams
	if err := json.Unmarshal(msg.Params, &p); err != nil || p.Name == "" {
		return errorMsg(msg.ID, InvalidParams, "tools/call requires name", nil)
	}
	result, err := s.callTool(p.Name, p.Arguments)
	if err != nil {
		if rpc, ok := err.(*RPCError); ok {
			return errorMsg(msg.ID, rpc.Code, rpc.Message, rpc.Data)
		}
		return errorMsg(msg.ID, InternalError, err.Error(), nil)
	}
	return resultMsg(msg.ID, result)
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(fmt.Sprintf(`{"jsonrpc":"2.0","error":{"code":-32603,"message":%q}}`, err.Error()))
	}
	return b
}

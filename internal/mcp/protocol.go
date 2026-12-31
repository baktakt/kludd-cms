// Package mcp implements a Model Context Protocol server using JSON-RPC 2.0
// and the Go standard library only.
//
// Supported protocol versions: 2024-11-05, 2025-03-26, 2025-06-18, 2025-11-25.
package mcp

import "encoding/json"

const (
	JSONRPCVersion = "2.0"
	LatestProtocol = "2025-11-25"
	ServerName     = "kludd-cms"
	ParseError     = -32700
	InvalidRequest = -32600
	MethodNotFound = -32601
	InvalidParams  = -32602
	InternalError  = -32603
)

// SupportedProtocols lists versions this server will negotiate.
var SupportedProtocols = []string{
	"2025-11-25",
	"2025-06-18",
	"2025-03-26",
	"2024-11-05",
}

// Message is a JSON-RPC 2.0 request, notification, or response.
type Message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError is a JSON-RPC error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *RPCError) Error() string { return e.Message }

// IsNotification reports whether the message has no id.
func (m Message) IsNotification() bool {
	return len(m.ID) == 0 || string(m.ID) == "null"
}

// IsRequest reports whether the message is a method call with an id.
func (m Message) IsRequest() bool {
	return m.Method != "" && !m.IsNotification()
}

func resultMsg(id json.RawMessage, result any) Message {
	return Message{JSONRPC: JSONRPCVersion, ID: id, Result: result}
}

func errorMsg(id json.RawMessage, code int, message string, data any) Message {
	return Message{JSONRPC: JSONRPCVersion, ID: id, Error: &RPCError{Code: code, Message: message, Data: data}}
}

func negotiate(requested string) string {
	for _, v := range SupportedProtocols {
		if v == requested {
			return v
		}
	}
	return LatestProtocol
}

func protocolSupported(v string) bool {
	for _, p := range SupportedProtocols {
		if p == v {
			return true
		}
	}
	return false
}

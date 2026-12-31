package mcp

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/baktakt/kludd-cms/internal/cms"
	"github.com/baktakt/kludd-cms/internal/storage/filestore"
)

func testMCP(t *testing.T) *Server {
	t.Helper()
	st, err := filestore.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(cms.New(st, "en-US", 1<<20), "test")
}

func rpc(t *testing.T, s *Server, payload string) map[string]any {
	t.Helper()
	raw := s.Handle([]byte(payload))
	if raw == nil {
		t.Fatal("expected response")
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHandshakeAndTools(t *testing.T) {
	s := testMCP(t)
	init := rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}`)
	result := init["result"].(map[string]any)
	if result["protocolVersion"] != "2025-11-25" {
		t.Fatalf("version: %#v", result["protocolVersion"])
	}
	info := result["serverInfo"].(map[string]any)
	if info["name"] != "kludd-cms" {
		t.Fatalf("server name %v", info["name"])
	}
	if resp := s.Handle([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); resp != nil {
		t.Fatalf("notification should not reply: %s", resp)
	}
	listed := rpc(t, s, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	tools := listed["result"].(map[string]any)["tools"].([]any)
	if len(tools) < 8 {
		t.Fatalf("expected tools, got %d", len(tools))
	}
	created := rpc(t, s, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"create_content_type","arguments":{"id":"note","name":"Note","displayField":"title","fields":[{"id":"title","name":"Title","type":"Symbol","required":true}]}}}`)
	call := created["result"].(map[string]any)
	if call["isError"] == true {
		t.Fatalf("create_content_type: %#v", call)
	}
	entry := rpc(t, s, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"create_entry","arguments":{"content_type":"note","id":"n1","fields":{"title":"Hi"}}}}`)
	if entry["result"].(map[string]any)["isError"] == true {
		t.Fatalf("create_entry: %#v", entry)
	}
	pub := rpc(t, s, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"publish_entry","arguments":{"id":"n1"}}}`)
	if pub["result"].(map[string]any)["isError"] == true {
		t.Fatalf("publish_entry: %#v", pub)
	}
}

func TestStdio(t *testing.T) {
	s := testMCP(t)
	in := strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2025-06-18\",\"capabilities\":{},\"clientInfo\":{\"name\":\"t\",\"version\":\"0\"}}}\n{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\"}\n")
	var out bytes.Buffer
	if err := s.ServeStdio(in, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("stdio lines: %q", out.String())
	}
}

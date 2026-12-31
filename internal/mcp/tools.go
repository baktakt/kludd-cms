package mcp

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baktakt/kludd-cms/internal/cms"
	"github.com/baktakt/kludd-cms/internal/model"
)

// Tool describes an MCP tool.
type Tool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func toolList() []Tool {
	obj := func(props map[string]any, required ...string) map[string]any {
		s := map[string]any{"type": "object", "properties": props}
		if len(required) > 0 {
			s["required"] = required
		}
		return s
	}
	str := map[string]any{"type": "string"}
	return []Tool{
		{Name: "list_content_types", Title: "List content types", Description: "List all content types.", InputSchema: obj(map[string]any{})},
		{Name: "create_content_type", Title: "Create content type", Description: "Create a content type. Pass the Contentful-style content type object.", InputSchema: obj(map[string]any{
			"id": str, "name": str, "displayField": str, "description": str,
			"fields": map[string]any{"type": "array", "description": "Field definitions"},
		}, "name", "fields")},
		{Name: "list_entries", Title: "List entries", Description: "List entries, optionally filtered by content type.", InputSchema: obj(map[string]any{
			"content_type": str, "limit": map[string]any{"type": "integer"}, "skip": map[string]any{"type": "integer"},
		})},
		{Name: "get_entry", Title: "Get entry", Description: "Get a draft entry by id.", InputSchema: obj(map[string]any{"id": str}, "id")},
		{Name: "create_entry", Title: "Create entry", Description: "Create a draft entry. fields may be locale maps or flat values.", InputSchema: obj(map[string]any{
			"content_type": str, "id": str, "fields": map[string]any{"type": "object"},
		}, "content_type", "fields")},
		{Name: "update_entry", Title: "Update entry", Description: "Replace draft fields on an existing entry.", InputSchema: obj(map[string]any{
			"id": str, "fields": map[string]any{"type": "object"},
		}, "id", "fields")},
		{Name: "publish_entry", Title: "Publish entry", Description: "Validate required fields and publish an entry.", InputSchema: obj(map[string]any{"id": str}, "id")},
		{Name: "upload_asset", Title: "Upload asset", Description: "Create an asset and upload a file encoded as base64.", InputSchema: obj(map[string]any{
			"title": str, "fileName": str, "contentType": str,
			"data":    map[string]any{"type": "string", "description": "Base64-encoded file bytes"},
			"publish": map[string]any{"type": "boolean"},
		}, "fileName", "data")},
	}
}

func (s *Server) callTool(name string, args json.RawMessage) (any, error) {
	var m map[string]any
	if len(args) > 0 && string(args) != "null" {
		if err := json.Unmarshal(args, &m); err != nil {
			return nil, &RPCError{Code: InvalidParams, Message: "arguments must be an object"}
		}
	}
	if m == nil {
		m = map[string]any{}
	}
	switch name {
	case "list_content_types":
		list, err := s.CMS.ListContentTypes()
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(list), nil
	case "create_content_type":
		ct, err := contentTypeFromArgs(m)
		if err != nil {
			return toolError(err), nil
		}
		out, err := s.CMS.CreateContentType(ct)
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(out), nil
	case "list_entries":
		q := cms.EntryQuery{
			ContentType: strArg(m, "content_type"),
			Limit:       intArg(m, "limit", 100),
			Skip:        intArg(m, "skip", 0),
		}
		list, total, err := s.CMS.ListEntries(q)
		if err != nil {
			return toolError(err), nil
		}
		items := make([]map[string]any, 0, len(list))
		for _, e := range list {
			items = append(items, cms.ManagementEntry(e))
		}
		return toolJSON(map[string]any{"total": total, "items": items}), nil
	case "get_entry":
		id := strArg(m, "id")
		if id == "" {
			return toolError(fmt.Errorf("id is required")), nil
		}
		e, err := s.CMS.GetEntry(id)
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(cms.ManagementEntry(e)), nil
	case "create_entry":
		ct := strArg(m, "content_type")
		fields, _ := m["fields"].(map[string]any)
		e, err := s.CMS.CreateEntry(ct, strArg(m, "id"), model.Fields(fields))
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(cms.ManagementEntry(e)), nil
	case "update_entry":
		id := strArg(m, "id")
		fields, _ := m["fields"].(map[string]any)
		e, err := s.CMS.UpdateEntry(id, model.Fields(fields), 0)
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(cms.ManagementEntry(e)), nil
	case "publish_entry":
		e, err := s.CMS.PublishEntry(strArg(m, "id"))
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(cms.ManagementEntry(e)), nil
	case "upload_asset":
		return s.uploadAssetTool(m)
	default:
		return nil, &RPCError{Code: InvalidParams, Message: "unknown tool: " + name}
	}
}

func (s *Server) uploadAssetTool(m map[string]any) (any, error) {
	raw, err := base64.StdEncoding.DecodeString(strArg(m, "data"))
	if err != nil {
		return toolError(fmt.Errorf("data must be standard base64")), nil
	}
	a, err := s.CMS.CreateAsset("", strArg(m, "title"), "")
	if err != nil {
		return toolError(err), nil
	}
	a, err = s.CMS.UploadAssetFile(a.Sys.ID, strArg(m, "fileName"), strArg(m, "contentType"), strings.NewReader(string(raw)))
	if err != nil {
		return toolError(err), nil
	}
	if b, _ := m["publish"].(bool); b {
		a, err = s.CMS.PublishAsset(a.Sys.ID)
		if err != nil {
			return toolError(err), nil
		}
	}
	return toolJSON(cms.ManagementAsset(a)), nil
}

func contentTypeFromArgs(m map[string]any) (*model.ContentType, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	var ct model.ContentType
	if err := json.Unmarshal(b, &ct); err != nil {
		return nil, err
	}
	if ct.Sys.ID == "" {
		ct.Sys.ID = strArg(m, "id")
	}
	return &ct, nil
}

func toolJSON(v any) map[string]any {
	b, _ := json.MarshalIndent(v, "", "  ")
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": string(b)}},
		"isError": false,
	}
}

func toolError(err error) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": err.Error()}},
		"isError": true,
	}
}

func strArg(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func intArg(m map[string]any, key string, fallback int) int {
	switch n := m[key].(type) {
	case float64:
		return int(n)
	case json.Number:
		i, err := n.Int64()
		if err == nil {
			return int(i)
		}
	}
	return fallback
}

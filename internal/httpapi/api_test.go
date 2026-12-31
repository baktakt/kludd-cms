package httpapi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/baktakt/kludd-cms/internal/cms"
	"github.com/baktakt/kludd-cms/internal/imagepipe"
	"github.com/baktakt/kludd-cms/internal/mcp"
	"github.com/baktakt/kludd-cms/internal/storage/filestore"
)

func testServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := filestore.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := cms.New(st, "en-US", 1<<20)
	s := &Server{
		CMS:        svc,
		APIKey:     "mgmt-secret",
		PreviewKey: "mgmt-secret",
		Cache:      &imagepipe.Cache{Dir: filepath.Join(dir, "cache", "images")},
		MCP:        mcp.New(svc, "test"),
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, "mgmt-secret"
}

func doJSON(t *testing.T, method, url, token string, body any) *http.Response {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestManagementDeliveryAndImage(t *testing.T) {
	ts, key := testServer(t)

	resp := doJSON(t, "POST", ts.URL+"/api/management/content_types", "", map[string]any{"name": "Nope"})
	if resp.StatusCode != 401 {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "POST", ts.URL+"/api/management/content_types", key, map[string]any{
		"sys":          map[string]any{"id": "article"},
		"name":         "Article",
		"displayField": "title",
		"fields": []map[string]any{
			{"id": "title", "name": "Title", "type": "Symbol", "required": true},
			{"id": "hero", "name": "Hero", "type": "Link", "linkType": "Asset"},
		},
	})
	if resp.StatusCode != 201 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("create type: %d %s", resp.StatusCode, b)
	}
	resp.Body.Close()

	resp = doJSON(t, "POST", ts.URL+"/api/management/assets", key, map[string]any{
		"sys":    map[string]any{"id": "heroimg"},
		"fields": map[string]any{"title": "Hero"},
	})
	if resp.StatusCode != 201 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("create asset: %d %s", resp.StatusCode, b)
	}
	resp.Body.Close()

	img := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{20, 80, 180, 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/management/assets/heroimg/file?fileName=hero.png", bytes.NewReader(pngBuf.Bytes()))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "image/png")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("upload: %d %s", resp.StatusCode, b)
	}
	resp.Body.Close()

	resp = doJSON(t, "PUT", ts.URL+"/api/management/assets/heroimg/published", key, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("publish asset: %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "POST", ts.URL+"/api/management/entries?content_type=article", key, map[string]any{
		"sys": map[string]any{"id": "welcome"},
		"fields": map[string]any{
			"title": map[string]any{"en-US": "Welcome"},
			"hero": map[string]any{"en-US": map[string]any{
				"sys": map[string]any{"type": "Link", "linkType": "Asset", "id": "heroimg"},
			}},
		},
	})
	if resp.StatusCode != 201 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("create entry: %d %s", resp.StatusCode, b)
	}
	resp.Body.Close()

	resp = doJSON(t, "GET", ts.URL+"/api/delivery/entries/welcome", "", nil)
	if resp.StatusCode != 404 {
		t.Fatalf("draft should be hidden, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "PUT", ts.URL+"/api/management/entries/welcome/published", key, nil)
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("publish: %d %s", resp.StatusCode, b)
	}
	resp.Body.Close()

	resp = doJSON(t, "GET", ts.URL+"/api/delivery/entries?content_type=article&fields.title=Welcome&include=1", "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("delivery list: %d", resp.StatusCode)
	}
	var col map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&col); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if int(col["total"].(float64)) != 1 {
		t.Fatalf("delivery total: %#v", col)
	}
	items := col["items"].([]any)
	fields := items[0].(map[string]any)["fields"].(map[string]any)
	if fields["title"] != "Welcome" {
		t.Fatalf("flattened title: %#v", fields)
	}
	if col["includes"] == nil {
		t.Fatal("expected includes")
	}

	resp, err = http.Get(ts.URL + "/images/heroimg?w=8&h=8&fit=cover&fm=jpeg&q=70")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("image: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "public, max-age=86400" {
		t.Fatalf("public cache control: %q", cc)
	}
	resp.Body.Close()

	// second request should hit the disk cache
	resp, err = http.Get(ts.URL + "/images/heroimg?w=8&h=8&fit=cover&fm=jpeg&q=70")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("cached image: %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestMCPHTTP(t *testing.T) {
	ts, key := testServer(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}`
	req, _ := http.NewRequest("POST", ts.URL+"/mcp", bytes.NewReader([]byte(body)))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("initialize: %d %s", resp.StatusCode, b)
	}
	sid := resp.Header.Get("Mcp-Session-Id")
	resp.Body.Close()
	if sid == "" {
		t.Fatal("missing session id")
	}

	req, _ = http.NewRequest("POST", ts.URL+"/mcp", bytes.NewReader([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Mcp-Session-Id", sid)
	req.Header.Set("MCP-Protocol-Version", "2025-11-25")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 202 {
		t.Fatalf("initialized notify: %d", resp.StatusCode)
	}
	resp.Body.Close()

	req, _ = http.NewRequest("POST", ts.URL+"/mcp", bytes.NewReader([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Mcp-Session-Id", sid)
	req.Header.Set("MCP-Protocol-Version", "2025-11-25")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var listed map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	tools := listed["result"].(map[string]any)["tools"].([]any)
	if len(tools) == 0 {
		t.Fatal("no tools")
	}
}

package httpapi

import (
	"bytes"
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

func TestImageAccessPublishedPreviewAndToken(t *testing.T) {
	dir := t.TempDir()
	st, err := filestore.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := cms.New(st, "en-US", 1<<20)
	s := &Server{
		CMS:         svc,
		APIKey:      "mgmt-secret",
		DeliveryKey: "deliv-secret",
		PreviewKey:  "prev-secret",
		Cache:       &imagepipe.Cache{Dir: filepath.Join(dir, "cache", "images")},
		MCP:         mcp.New(svc, "test"),
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	pngBytes := solidPNG(t, 12, 8)
	createAndUpload(t, ts.URL, "mgmt-secret", "draftimg", pngBytes)

	resp, err := http.Get(ts.URL + "/images/draftimg?w=4&fm=png")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 401 {
		t.Fatalf("missing delivery token: %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "GET", ts.URL+"/images/draftimg?w=4&fm=png", "deliv-secret", nil)
	if resp.StatusCode != 404 {
		t.Fatalf("unpublished image should be hidden, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "GET", ts.URL+"/assets/draftimg/file", "deliv-secret", nil)
	if resp.StatusCode != 404 {
		t.Fatalf("unpublished file should be hidden, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "GET", ts.URL+"/api/preview/images/draftimg?w=4&fm=png", "prev-secret", nil)
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("preview image: %d %s", resp.StatusCode, b)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("preview cache control: %q", cc)
	}
	resp.Body.Close()

	resp = doJSON(t, "PUT", ts.URL+"/api/management/assets/draftimg/published", "mgmt-secret", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("publish: %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "GET", ts.URL+"/images/draftimg?w=4&fm=jpeg&q=70", "deliv-secret", nil)
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("published image: %d %s", resp.StatusCode, b)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("token-protected cache control: %q", cc)
	}
	resp.Body.Close()

	req, _ := http.NewRequest("GET", ts.URL+"/assets/draftimg/file?access_token=deliv-secret", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("access_token query: %d", resp.StatusCode)
	}
	resp.Body.Close()

	// A later draft upload must not change published delivery bytes.
	createAndUpload(t, ts.URL, "mgmt-secret", "draftimg", solidPNG(t, 20, 10))
	resp = doJSON(t, "GET", ts.URL+"/api/delivery/assets/draftimg", "deliv-secret", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("delivery asset: %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = doJSON(t, "GET", ts.URL+"/images/draftimg", "deliv-secret", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("published original: %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !bytes.Equal(body, pngBytes) {
		t.Fatal("delivery served draft bytes after a later upload")
	}
}

func TestTransformRejectsPixelLimit(t *testing.T) {
	ts, key := testServer(t)
	createAndUpload(t, ts.URL, key, "big", solidPNG(t, 16, 16))
	resp := doJSON(t, "PUT", ts.URL+"/api/management/assets/big/published", key, nil)
	resp.Body.Close()

	// Reach into the running service by repeating the request after lowering the cap
	// through a dedicated server with a tiny limit.
	dir := t.TempDir()
	st, err := filestore.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := cms.New(st, "en-US", 1<<20)
	svc.MaxImagePixels = 50
	s := &Server{
		CMS:        svc,
		APIKey:     key,
		PreviewKey: key,
		Cache:      &imagepipe.Cache{Dir: filepath.Join(dir, "cache", "images")},
	}
	limited := httptest.NewServer(s.Handler())
	t.Cleanup(limited.Close)
	createAndUploadAllowError(t, limited.URL, key, "toobig", solidPNG(t, 16, 16), 400)

	svc.MaxImagePixels = 10_000
	createAndUpload(t, limited.URL, key, "okimg", solidPNG(t, 16, 16))
	resp = doJSON(t, "PUT", limited.URL+"/api/management/assets/okimg/published", key, nil)
	resp.Body.Close()
	svc.MaxImagePixels = 50
	resp, err = http.Get(limited.URL + "/images/okimg?w=4&fm=png")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 400 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("transform should reject oversized source, got %d %s", resp.StatusCode, b)
	}
	resp.Body.Close()
}

func solidPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{10, 20, 30, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func createAndUpload(t *testing.T, base, key, id string, pngBytes []byte) {
	t.Helper()
	createAndUploadAllowError(t, base, key, id, pngBytes, 0)
}

func createAndUploadAllowError(t *testing.T, base, key, id string, pngBytes []byte, wantUpload int) {
	t.Helper()
	resp := doJSON(t, "POST", base+"/api/management/assets", key, map[string]any{
		"sys":    map[string]any{"id": id},
		"fields": map[string]any{"title": id},
	})
	if resp.StatusCode != 201 && resp.StatusCode != 409 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("create asset: %d %s", resp.StatusCode, b)
	}
	resp.Body.Close()
	req, _ := http.NewRequest("POST", base+"/api/management/assets/"+id+"/file?fileName="+id+".png", bytes.NewReader(pngBytes))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "image/png")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if wantUpload == 0 {
		if resp.StatusCode != 200 {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("upload: %d %s", resp.StatusCode, b)
		}
		return
	}
	if resp.StatusCode != wantUpload {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("upload status %d want %d: %s", resp.StatusCode, wantUpload, b)
	}
}

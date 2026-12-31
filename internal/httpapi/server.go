// Package httpapi exposes the management, delivery, preview, image, and MCP HTTP endpoints.
package httpapi

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/baktakt/kludd-cms/internal/cms"
	"github.com/baktakt/kludd-cms/internal/imagepipe"
	"github.com/baktakt/kludd-cms/internal/mcp"
	"github.com/baktakt/kludd-cms/internal/web"
)

const userAgent = "kludd-cms"

// Server is the HTTP front door for kludd-cms.
type Server struct {
	CMS         *cms.Service
	APIKey      string
	DeliveryKey string
	PreviewKey  string
	Cache       *imagepipe.Cache
	MCP         *mcp.Server
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})

	admin, err := fs.Sub(web.FS, ".")
	if err == nil {
		mux.Handle("GET /{$}", http.FileServer(http.FS(admin)))
	}

	mux.HandleFunc("GET /api/management/content_types", s.requireManagement(s.listContentTypes))
	mux.HandleFunc("POST /api/management/content_types", s.requireManagement(s.createContentType))
	mux.HandleFunc("GET /api/management/content_types/{id}", s.requireManagement(s.getContentType))
	mux.HandleFunc("PUT /api/management/content_types/{id}", s.requireManagement(s.putContentType))
	mux.HandleFunc("DELETE /api/management/content_types/{id}", s.requireManagement(s.deleteContentType))
	mux.HandleFunc("PUT /api/management/content_types/{id}/published", s.requireManagement(s.publishContentType))

	mux.HandleFunc("GET /api/management/entries", s.requireManagement(s.listManagementEntries))
	mux.HandleFunc("POST /api/management/entries", s.requireManagement(s.createEntry))
	mux.HandleFunc("GET /api/management/entries/{id}", s.requireManagement(s.getManagementEntry))
	mux.HandleFunc("PUT /api/management/entries/{id}", s.requireManagement(s.putEntry))
	mux.HandleFunc("DELETE /api/management/entries/{id}", s.requireManagement(s.deleteEntry))
	mux.HandleFunc("PUT /api/management/entries/{id}/published", s.requireManagement(s.publishEntry))
	mux.HandleFunc("DELETE /api/management/entries/{id}/published", s.requireManagement(s.unpublishEntry))

	mux.HandleFunc("GET /api/management/assets", s.requireManagement(s.listManagementAssets))
	mux.HandleFunc("POST /api/management/assets", s.requireManagement(s.createAsset))
	mux.HandleFunc("GET /api/management/assets/{id}", s.requireManagement(s.getManagementAsset))
	mux.HandleFunc("PUT /api/management/assets/{id}", s.requireManagement(s.putAsset))
	mux.HandleFunc("DELETE /api/management/assets/{id}", s.requireManagement(s.deleteAsset))
	mux.HandleFunc("POST /api/management/assets/{id}/file", s.requireManagement(s.uploadAssetFile))
	mux.HandleFunc("PUT /api/management/assets/{id}/file", s.requireManagement(s.uploadAssetFile))
	mux.HandleFunc("PUT /api/management/assets/{id}/published", s.requireManagement(s.publishAsset))
	mux.HandleFunc("DELETE /api/management/assets/{id}/published", s.requireManagement(s.unpublishAsset))

	mux.HandleFunc("GET /api/delivery/content_types", s.requireDelivery(s.deliveryContentTypes))
	mux.HandleFunc("GET /api/delivery/content_types/{id}", s.requireDelivery(s.deliveryContentType))
	mux.HandleFunc("GET /api/delivery/entries", s.requireDelivery(s.deliveryEntries))
	mux.HandleFunc("GET /api/delivery/entries/{id}", s.requireDelivery(s.deliveryEntry))
	mux.HandleFunc("GET /api/delivery/assets", s.requireDelivery(s.deliveryAssets))
	mux.HandleFunc("GET /api/delivery/assets/{id}", s.requireDelivery(s.deliveryAsset))

	mux.HandleFunc("GET /api/preview/entries", s.requirePreview(s.previewEntries))
	mux.HandleFunc("GET /api/preview/entries/{id}", s.requirePreview(s.previewEntry))
	mux.HandleFunc("GET /api/preview/assets", s.requirePreview(s.previewAssets))
	mux.HandleFunc("GET /api/preview/assets/{id}", s.requirePreview(s.previewAsset))

	mux.HandleFunc("GET /assets/{id}/file", s.serveAssetFile)
	mux.HandleFunc("GET /images/{id}", s.serveImage)
	mux.HandleFunc("GET /api/preview/assets/{id}/file", s.previewAssetFile)
	mux.HandleFunc("GET /api/preview/images/{id}", s.previewImage)

	if s.MCP != nil {
		mux.Handle("/mcp", s.mcpHTTP())
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Server", userAgent)
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) mcpHTTP() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodDelete {
			if !tokenOK(bearerOrQuery(r), s.APIKey) {
				writeError(w, 401, "AccessDenied", "missing or invalid management API key")
				return
			}
		} else if r.Method == http.MethodDelete {
			if !tokenOK(bearerOrQuery(r), s.APIKey) {
				writeError(w, 401, "AccessDenied", "missing or invalid management API key")
				return
			}
		}
		s.MCP.ServeHTTP(w, r)
	})
}

func queryFilters(r *http.Request) map[string]string {
	out := map[string]string{}
	reserved := map[string]bool{
		"content_type": true, "limit": true, "skip": true, "order": true,
		"locale": true, "include": true, "access_token": true,
		"w": true, "h": true, "width": true, "height": true,
		"fit": true, "fm": true, "format": true, "q": true, "quality": true,
		"preview": true,
	}
	for k, vs := range r.URL.Query() {
		if reserved[k] || len(vs) == 0 {
			continue
		}
		key := k
		key = strings.TrimSuffix(key, "[eq]")
		out[key] = vs[0]
	}
	return out
}

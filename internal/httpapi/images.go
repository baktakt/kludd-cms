package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/baktakt/kludd-cms/internal/imagepipe"
	"github.com/baktakt/kludd-cms/internal/model"
)

func (s *Server) serveAssetFile(w http.ResponseWriter, r *http.Request) {
	s.serveBinary(w, r, false, false)
}

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) {
	s.serveBinary(w, r, true, false)
}

func (s *Server) previewAssetFile(w http.ResponseWriter, r *http.Request) {
	s.serveBinary(w, r, false, true)
}

func (s *Server) previewImage(w http.ResponseWriter, r *http.Request) {
	s.serveBinary(w, r, true, true)
}

func (s *Server) serveBinary(w http.ResponseWriter, r *http.Request, transform, preview bool) {
	if preview {
		if !tokenOK(bearerOrQuery(r), s.PreviewKey) {
			writeError(w, 401, "AccessDenied", "missing or invalid preview API key")
			return
		}
	} else if s.DeliveryKey != "" && !tokenOK(bearerOrQuery(r), s.DeliveryKey) {
		writeError(w, 401, "AccessDenied", "missing or invalid delivery API key")
		return
	}

	id := r.PathValue("id")
	a, err := s.CMS.GetAsset(id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if !preview && a.Published == nil {
		writeError(w, 404, "NotFound", "asset is not published")
		return
	}

	view := a
	if !preview && a.Published != nil {
		view = &model.Asset{Sys: a.Published.Sys, Fields: a.Published.Fields, Published: a.Published}
	}

	var f io.ReadCloser
	if preview {
		f, err = s.CMS.Store.OpenAssetFile(id)
	} else {
		f, err = s.CMS.Store.OpenPublishedAssetFile(id)
	}
	if err != nil {
		writeError(w, 404, "NotFound", "asset file not found")
		return
	}
	defer f.Close()

	opts := parseImageOptions(r)
	cacheCtl := s.binaryCacheControl(preview)
	if !transform || !opts.NeedsTransform() {
		ctype := fileContentType(view, s.CMS.DefaultLocale)
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Cache-Control", cacheCtl)
		if s.DeliveryKey != "" || preview {
			w.Header().Set("Vary", "Authorization")
		}
		_, _ = io.Copy(w, f)
		return
	}

	version := view.Sys.Version
	mode := "published"
	if preview {
		mode = "preview"
		version = a.Sys.Version
	}
	key := imagepipe.KeyMode(id, version, mode, opts)
	if cached, ok := s.Cache.Get(key); ok {
		writeImage(w, cached, contentTypeFor(opts, cached), cacheCtl, s.DeliveryKey != "" || preview)
		return
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		writeError(w, 500, "ServerError", "failed to read asset")
		return
	}
	res, err := imagepipe.TransformLimit(bytes.NewReader(raw), opts, s.CMS.MaxImagePixels)
	if err != nil {
		writeError(w, 400, "BadRequest", err.Error())
		return
	}
	_ = s.Cache.Put(key, res.Data)
	writeImage(w, res.Data, res.ContentType, cacheCtl, s.DeliveryKey != "" || preview)
}

func (s *Server) binaryCacheControl(preview bool) string {
	if preview || s.DeliveryKey != "" {
		return "private, no-store"
	}
	return "public, max-age=86400"
}

func fileContentType(a *model.Asset, locale string) string {
	if file, ok := a.Fields.File[locale]; ok && file.ContentType != "" {
		return file.ContentType
	}
	for _, file := range a.Fields.File {
		if file.ContentType != "" {
			return file.ContentType
		}
	}
	return "application/octet-stream"
}

func writeImage(w http.ResponseWriter, data []byte, ctype, cacheCtl string, varyAuth bool) {
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", cacheCtl)
	if varyAuth {
		w.Header().Set("Vary", "Authorization")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(200)
	_, _ = w.Write(data)
}

func contentTypeFor(opts imagepipe.Options, data []byte) string {
	switch strings.ToLower(opts.Format) {
	case "png":
		return "image/png"
	case "jpeg", "jpg":
		return "image/jpeg"
	}
	if len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n" {
		return "image/png"
	}
	return "image/jpeg"
}

func parseImageOptions(r *http.Request) imagepipe.Options {
	q := r.URL.Query()
	w := firstInt(q.Get("w"), q.Get("width"))
	h := firstInt(q.Get("h"), q.Get("height"))
	quality := firstInt(q.Get("q"), q.Get("quality"))
	format := q.Get("fm")
	if format == "" {
		format = q.Get("format")
	}
	return imagepipe.Options{
		Width:   w,
		Height:  h,
		Fit:     q.Get("fit"),
		Format:  format,
		Quality: quality,
	}
}

func firstInt(vals ...string) int {
	for _, v := range vals {
		if v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err == nil {
			return n
		}
	}
	return 0
}

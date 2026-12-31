package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/baktakt/kludd-cms/internal/imagepipe"
)

func (s *Server) serveAssetFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a, err := s.CMS.GetAsset(id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	f, err := s.CMS.Store.OpenAssetFile(id)
	if err != nil {
		writeError(w, 404, "NotFound", "asset file not found")
		return
	}
	defer f.Close()
	ctype := "application/octet-stream"
	if file, ok := a.Fields.File[s.CMS.DefaultLocale]; ok && file.ContentType != "" {
		ctype = file.ContentType
	}
	w.Header().Set("Content-Type", ctype)
	_, _ = io.Copy(w, f)
}

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a, err := s.CMS.GetAsset(id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	opts := parseImageOptions(r)
	f, err := s.CMS.Store.OpenAssetFile(id)
	if err != nil {
		writeError(w, 404, "NotFound", "asset file not found")
		return
	}
	defer f.Close()

	if !opts.NeedsTransform() {
		ctype := "application/octet-stream"
		if file, ok := a.Fields.File[s.CMS.DefaultLocale]; ok && file.ContentType != "" {
			ctype = file.ContentType
		}
		w.Header().Set("Content-Type", ctype)
		_, _ = io.Copy(w, f)
		return
	}

	key := imagepipe.Key(id, a.Sys.Version, opts)
	if cached, ok := s.Cache.Get(key); ok {
		writeImage(w, cached, contentTypeFor(opts, cached))
		return
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		writeError(w, 500, "ServerError", "failed to read asset")
		return
	}
	res, err := imagepipe.Transform(bytes.NewReader(raw), opts)
	if err != nil {
		writeError(w, 400, "BadRequest", err.Error())
		return
	}
	_ = s.Cache.Put(key, res.Data)
	writeImage(w, res.Data, res.ContentType)
}

func writeImage(w http.ResponseWriter, data []byte, ctype string) {
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "public, max-age=31536000")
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

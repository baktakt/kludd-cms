package httpapi

import (
	"io"
	"net/http"
	"strings"

	"github.com/baktakt/kludd-cms/internal/cms"
	"github.com/baktakt/kludd-cms/internal/model"
)

func (s *Server) listContentTypes(w http.ResponseWriter, r *http.Request) {
	list, err := s.CMS.ListContentTypes()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.Collection(list, len(list), 0, len(list), nil))
}

func (s *Server) createContentType(w http.ResponseWriter, r *http.Request) {
	var ct model.ContentType
	if err := decodeJSON(r, &ct); err != nil {
		writeError(w, 400, "BadRequest", "invalid JSON body")
		return
	}
	out, err := s.CMS.CreateContentType(&ct)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 201, out)
}

func (s *Server) getContentType(w http.ResponseWriter, r *http.Request) {
	ct, err := s.CMS.GetContentType(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, ct)
}

func (s *Server) putContentType(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var ct model.ContentType
	if err := decodeJSON(r, &ct); err != nil {
		writeError(w, 400, "BadRequest", "invalid JSON body")
		return
	}
	existing, err := s.CMS.GetContentType(id)
	if err != nil {
		// PUT can create, matching common CMS management APIs.
		ct.Sys.ID = id
		out, cerr := s.CMS.CreateContentType(&ct)
		if cerr != nil {
			writeServiceError(w, cerr)
			return
		}
		writeJSON(w, 201, out)
		return
	}
	_ = existing
	out, err := s.CMS.UpdateContentType(id, &ct, versionHeader(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) deleteContentType(w http.ResponseWriter, r *http.Request) {
	if err := s.CMS.DeleteContentType(r.PathValue("id")); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) publishContentType(w http.ResponseWriter, r *http.Request) {
	ct, err := s.CMS.PublishContentType(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, ct)
}

type entryWrite struct {
	Sys    model.Sys    `json:"sys"`
	Fields model.Fields `json:"fields"`
}

func (s *Server) listManagementEntries(w http.ResponseWriter, r *http.Request) {
	q := parseEntryQuery(r, false)
	list, total, err := s.CMS.ListEntries(q)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, e := range list {
		items = append(items, cms.ManagementEntry(e))
	}
	writeJSON(w, 200, cms.Collection(items, total, q.Skip, q.Limit, nil))
}

func (s *Server) createEntry(w http.ResponseWriter, r *http.Request) {
	var body entryWrite
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, 400, "BadRequest", "invalid JSON body")
		return
	}
	ctID := r.URL.Query().Get("content_type")
	if ctID == "" && body.Sys.ContentType != nil {
		ctID = body.Sys.ContentType.Sys.ID
	}
	if ctID == "" {
		writeError(w, 400, "BadRequest", "content_type is required")
		return
	}
	out, err := s.CMS.CreateEntry(ctID, body.Sys.ID, body.Fields)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 201, cms.ManagementEntry(out))
}

func (s *Server) getManagementEntry(w http.ResponseWriter, r *http.Request) {
	e, err := s.CMS.GetEntry(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.ManagementEntry(e))
}

func (s *Server) putEntry(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body entryWrite
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, 400, "BadRequest", "invalid JSON body")
		return
	}
	if _, err := s.CMS.GetEntry(id); err != nil {
		ctID := r.URL.Query().Get("content_type")
		if ctID == "" && body.Sys.ContentType != nil {
			ctID = body.Sys.ContentType.Sys.ID
		}
		if ctID == "" {
			writeError(w, 400, "BadRequest", "content_type is required to create an entry")
			return
		}
		out, cerr := s.CMS.CreateEntry(ctID, id, body.Fields)
		if cerr != nil {
			writeServiceError(w, cerr)
			return
		}
		writeJSON(w, 201, cms.ManagementEntry(out))
		return
	}
	out, err := s.CMS.UpdateEntry(id, body.Fields, versionHeader(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.ManagementEntry(out))
}

func (s *Server) deleteEntry(w http.ResponseWriter, r *http.Request) {
	if err := s.CMS.DeleteEntry(r.PathValue("id")); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) publishEntry(w http.ResponseWriter, r *http.Request) {
	e, err := s.CMS.PublishEntry(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.ManagementEntry(e))
}

func (s *Server) unpublishEntry(w http.ResponseWriter, r *http.Request) {
	e, err := s.CMS.UnpublishEntry(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.ManagementEntry(e))
}

type assetWrite struct {
	Sys    model.Sys `json:"sys"`
	Fields struct {
		Title       any `json:"title"`
		Description any `json:"description"`
	} `json:"fields"`
}

func localeString(v any, locale string) string {
	switch t := v.(type) {
	case string:
		return t
	case map[string]any:
		if s, ok := t[locale].(string); ok {
			return s
		}
		for _, val := range t {
			if s, ok := val.(string); ok {
				return s
			}
		}
	}
	return ""
}

func (s *Server) listManagementAssets(w http.ResponseWriter, r *http.Request) {
	list, err := s.CMS.ListAssets()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, a := range list {
		items = append(items, cms.ManagementAsset(a))
	}
	writeJSON(w, 200, cms.Collection(items, len(items), 0, len(items), nil))
}

func (s *Server) createAsset(w http.ResponseWriter, r *http.Request) {
	var body assetWrite
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, 400, "BadRequest", "invalid JSON body")
		return
	}
	out, err := s.CMS.CreateAsset(body.Sys.ID, localeString(body.Fields.Title, s.CMS.DefaultLocale), localeString(body.Fields.Description, s.CMS.DefaultLocale))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 201, cms.ManagementAsset(out))
}

func (s *Server) getManagementAsset(w http.ResponseWriter, r *http.Request) {
	a, err := s.CMS.GetAsset(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.ManagementAsset(a))
}

func (s *Server) putAsset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body assetWrite
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, 400, "BadRequest", "invalid JSON body")
		return
	}
	if _, err := s.CMS.GetAsset(id); err != nil {
		out, cerr := s.CMS.CreateAsset(id, localeString(body.Fields.Title, s.CMS.DefaultLocale), localeString(body.Fields.Description, s.CMS.DefaultLocale))
		if cerr != nil {
			writeServiceError(w, cerr)
			return
		}
		writeJSON(w, 201, cms.ManagementAsset(out))
		return
	}
	out, err := s.CMS.UpdateAsset(id, localeString(body.Fields.Title, s.CMS.DefaultLocale), localeString(body.Fields.Description, s.CMS.DefaultLocale), versionHeader(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.ManagementAsset(out))
}

func (s *Server) deleteAsset(w http.ResponseWriter, r *http.Request) {
	if err := s.CMS.DeleteAsset(r.PathValue("id")); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) uploadAssetFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	fileName := r.URL.Query().Get("fileName")
	contentType := r.Header.Get("Content-Type")
	var reader io.Reader = r.Body
	if strings.HasPrefix(contentType, "multipart/form-data") {
		if err := r.ParseMultipartForm(s.CMS.MaxUpload); err != nil {
			writeError(w, 400, "BadRequest", "invalid multipart upload")
			return
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			writeError(w, 400, "BadRequest", "multipart field \"file\" is required")
			return
		}
		defer f.Close()
		reader = f
		if fileName == "" {
			fileName = hdr.Filename
		}
		contentType = hdr.Header.Get("Content-Type")
	} else {
		if fileName == "" {
			fileName = r.Header.Get("X-File-Name")
		}
		if contentType == "application/octet-stream" || contentType == "" {
			contentType = ""
		}
	}
	out, err := s.CMS.UploadAssetFile(id, fileName, contentType, reader)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.ManagementAsset(out))
}

func (s *Server) publishAsset(w http.ResponseWriter, r *http.Request) {
	a, err := s.CMS.PublishAsset(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.ManagementAsset(a))
}

func (s *Server) unpublishAsset(w http.ResponseWriter, r *http.Request) {
	a, err := s.CMS.UnpublishAsset(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.ManagementAsset(a))
}

func parseEntryQuery(r *http.Request, publishedOnly bool) cms.EntryQuery {
	q := r.URL.Query()
	limit := cms.ParseQueryInt(q.Get("limit"), 100)
	return cms.EntryQuery{
		ContentType:   q.Get("content_type"),
		Filters:       queryFilters(r),
		Limit:         limit,
		Skip:          cms.ParseQueryInt(q.Get("skip"), 0),
		Order:         q.Get("order"),
		Locale:        q.Get("locale"),
		Include:       cms.ParseQueryInt(q.Get("include"), 1),
		PublishedOnly: publishedOnly,
	}
}

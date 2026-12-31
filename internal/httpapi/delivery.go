package httpapi

import (
	"net/http"

	"github.com/baktakt/kludd-cms/internal/cms"
	"github.com/baktakt/kludd-cms/internal/model"
)

func (s *Server) deliveryContentTypes(w http.ResponseWriter, r *http.Request) {
	list, err := s.CMS.ListContentTypes()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.Collection(list, len(list), 0, len(list), nil))
}

func (s *Server) deliveryContentType(w http.ResponseWriter, r *http.Request) {
	ct, err := s.CMS.GetContentType(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, ct)
}

func (s *Server) deliveryEntries(w http.ResponseWriter, r *http.Request) {
	s.writeEntryCollection(w, r, true)
}

func (s *Server) previewEntries(w http.ResponseWriter, r *http.Request) {
	s.writeEntryCollection(w, r, false)
}

func (s *Server) writeEntryCollection(w http.ResponseWriter, r *http.Request, published bool) {
	q := parseEntryQuery(r, published)
	list, total, err := s.CMS.ListEntries(q)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	locale := q.Locale
	if locale == "" {
		locale = s.CMS.DefaultLocale
	}
	items := make([]map[string]any, 0, len(list))
	for _, e := range list {
		items = append(items, s.CMS.DeliveryEntry(e, locale, published))
	}
	inc, err := s.CMS.ResolveIncludes(list, locale, q.Include, published)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, 200, cms.Collection(items, total, q.Skip, q.Limit, inc))
}

func (s *Server) deliveryEntry(w http.ResponseWriter, r *http.Request) {
	s.writeOneEntry(w, r, true)
}

func (s *Server) previewEntry(w http.ResponseWriter, r *http.Request) {
	s.writeOneEntry(w, r, false)
}

func (s *Server) writeOneEntry(w http.ResponseWriter, r *http.Request, published bool) {
	e, err := s.CMS.GetEntry(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if published && e.Published == nil {
		writeError(w, 404, "NotFound", "entry is not published")
		return
	}
	locale := r.URL.Query().Get("locale")
	include := cms.ParseQueryInt(r.URL.Query().Get("include"), 1)
	out := s.CMS.DeliveryEntry(e, locale, published)
	inc, err := s.CMS.ResolveIncludes([]*model.Entry{e}, locale, include, published)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if inc != nil {
		out["includes"] = inc
	}
	writeJSON(w, 200, out)
}

func (s *Server) deliveryAssets(w http.ResponseWriter, r *http.Request) {
	s.writeAssetCollection(w, r, true)
}

func (s *Server) previewAssets(w http.ResponseWriter, r *http.Request) {
	s.writeAssetCollection(w, r, false)
}

func (s *Server) writeAssetCollection(w http.ResponseWriter, r *http.Request, published bool) {
	q := cms.AssetQuery{
		Limit:         cms.ParseQueryInt(r.URL.Query().Get("limit"), 100),
		Skip:          cms.ParseQueryInt(r.URL.Query().Get("skip"), 0),
		Locale:        r.URL.Query().Get("locale"),
		PublishedOnly: published,
	}
	list, total, err := s.CMS.ListPublishedAssets(q)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	locale := q.Locale
	if locale == "" {
		locale = s.CMS.DefaultLocale
	}
	items := make([]map[string]any, 0, len(list))
	for _, a := range list {
		items = append(items, s.CMS.DeliveryAsset(a, locale, published))
	}
	writeJSON(w, 200, cms.Collection(items, total, q.Skip, q.Limit, nil))
}

func (s *Server) deliveryAsset(w http.ResponseWriter, r *http.Request) {
	s.writeOneAsset(w, r, true)
}

func (s *Server) previewAsset(w http.ResponseWriter, r *http.Request) {
	s.writeOneAsset(w, r, false)
}

func (s *Server) writeOneAsset(w http.ResponseWriter, r *http.Request, published bool) {
	a, err := s.CMS.GetAsset(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if published && a.Published == nil {
		writeError(w, 404, "NotFound", "asset is not published")
		return
	}
	writeJSON(w, 200, s.CMS.DeliveryAsset(a, r.URL.Query().Get("locale"), published))
}

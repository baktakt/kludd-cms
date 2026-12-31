package cms

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"github.com/baktakt/kludd-cms/internal/model"
)

// EntryQuery selects entries for management, delivery, or preview.
type EntryQuery struct {
	ContentType   string
	Filters       map[string]string
	Limit         int
	Skip          int
	Order         string
	Locale        string
	Include       int
	PublishedOnly bool
}

// AssetQuery selects assets.
type AssetQuery struct {
	Limit         int
	Skip          int
	Order         string
	Locale        string
	PublishedOnly bool
}

// ListEntries returns management-style entries matching q.
func (s *Service) ListEntries(q EntryQuery) ([]*model.Entry, int, error) {
	all, err := s.Store.ListEntries()
	if err != nil {
		return nil, 0, err
	}
	locale := q.Locale
	if locale == "" {
		locale = s.DefaultLocale
	}
	var matched []*model.Entry
	for _, e := range all {
		if q.PublishedOnly && e.Published == nil {
			continue
		}
		view := e
		if q.PublishedOnly {
			view = publishedEntryView(e)
		}
		if q.ContentType != "" {
			if view.Sys.ContentType == nil || view.Sys.ContentType.Sys.ID != q.ContentType {
				continue
			}
		}
		if !matchFilters(view.Fields, q.Filters, locale) {
			continue
		}
		matched = append(matched, view)
	}
	sortEntries(matched, q.Order, locale)
	total := len(matched)
	return pageEntries(matched, q.Skip, q.Limit), total, nil
}

// ListPublishedAssets returns published assets matching q.
func (s *Service) ListPublishedAssets(q AssetQuery) ([]*model.Asset, int, error) {
	all, err := s.Store.ListAssets()
	if err != nil {
		return nil, 0, err
	}
	var matched []*model.Asset
	for _, a := range all {
		if q.PublishedOnly && a.Published == nil {
			continue
		}
		if q.PublishedOnly {
			matched = append(matched, publishedAssetView(a))
		} else {
			matched = append(matched, a)
		}
	}
	sort.Slice(matched, func(i, j int) bool { return matched[i].Sys.ID < matched[j].Sys.ID })
	total := len(matched)
	return pageAssets(matched, q.Skip, q.Limit), total, nil
}

func publishedEntryView(e *model.Entry) *model.Entry {
	if e.Published == nil {
		return e
	}
	return &model.Entry{Sys: e.Published.Sys, Fields: e.Published.Fields, Published: e.Published}
}

func publishedAssetView(a *model.Asset) *model.Asset {
	if a.Published == nil {
		return a
	}
	return &model.Asset{Sys: a.Published.Sys, Fields: a.Published.Fields, Published: a.Published}
}

func matchFilters(fields model.Fields, filters map[string]string, locale string) bool {
	for key, want := range filters {
		field := key
		field = strings.TrimPrefix(field, "fields.")
		raw, ok := fields[field]
		if !ok {
			return false
		}
		got := flattenOne(raw, locale)
		if stringify(got) != want {
			return false
		}
	}
	return true
}

func flattenOne(raw any, locale string) any {
	m, ok := raw.(map[string]any)
	if !ok {
		return raw
	}
	if v, ok := m[locale]; ok {
		return v
	}
	for _, v := range m {
		return v
	}
	return raw
}

func stringify(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

func sortEntries(list []*model.Entry, order, locale string) {
	desc := false
	field := order
	if strings.HasPrefix(field, "-") {
		desc = true
		field = field[1:]
	}
	if field == "" {
		field = "sys.createdAt"
	}
	sort.SliceStable(list, func(i, j int) bool {
		cmp := compareEntry(list[i], list[j], field, locale)
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})
}

func compareEntry(a, b *model.Entry, field, locale string) int {
	switch field {
	case "sys.id":
		return strings.Compare(a.Sys.ID, b.Sys.ID)
	case "sys.updatedAt":
		return compareTime(a.Sys.UpdatedAt, b.Sys.UpdatedAt)
	case "sys.createdAt":
		return compareTime(a.Sys.CreatedAt, b.Sys.CreatedAt)
	default:
		name := strings.TrimPrefix(field, "fields.")
		av := stringify(flattenOne(a.Fields[name], locale))
		bv := stringify(flattenOne(b.Fields[name], locale))
		return strings.Compare(av, bv)
	}
}

func compareTime(a, b interface{ UnixNano() int64 }) int {
	if a.UnixNano() < b.UnixNano() {
		return -1
	}
	if a.UnixNano() > b.UnixNano() {
		return 1
	}
	return 0
}

func pageEntries(list []*model.Entry, skip, limit int) []*model.Entry {
	if skip < 0 {
		skip = 0
	}
	if skip > len(list) {
		return []*model.Entry{}
	}
	list = list[skip:]
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	if limit < len(list) {
		list = list[:limit]
	}
	return list
}

func pageAssets(list []*model.Asset, skip, limit int) []*model.Asset {
	if skip < 0 {
		skip = 0
	}
	if skip > len(list) {
		return []*model.Asset{}
	}
	list = list[skip:]
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	if limit < len(list) {
		list = list[:limit]
	}
	return list
}

// DeliveryEntry is a flattened published or preview entry.
func (s *Service) DeliveryEntry(e *model.Entry, locale string, published bool) map[string]any {
	if locale == "" {
		locale = s.DefaultLocale
	}
	view := e
	if published {
		view = publishedEntryView(e)
	}
	sys := view.Sys
	sys.Locale = locale
	if published && view.Sys.FirstPublishedAt != nil {
		// Contentful CDA uses createdAt/updatedAt for publish times.
		sys.CreatedAt = *view.Sys.FirstPublishedAt
		if view.Sys.PublishedAt != nil {
			sys.UpdatedAt = *view.Sys.PublishedAt
		}
	}
	return map[string]any{
		"sys":    sys,
		"fields": model.FlattenFields(view.Fields, locale, s.DefaultLocale),
	}
}

// DeliveryAsset is a flattened published or preview asset.
func (s *Service) DeliveryAsset(a *model.Asset, locale string, published bool) map[string]any {
	if locale == "" {
		locale = s.DefaultLocale
	}
	view := a
	if published {
		view = publishedAssetView(a)
	}
	sys := view.Sys
	sys.Locale = locale
	fields := map[string]any{}
	if t := view.Fields.Title[locale]; t != "" {
		fields["title"] = t
	} else if t := view.Fields.Title[s.DefaultLocale]; t != "" {
		fields["title"] = t
	}
	if d := view.Fields.Description[locale]; d != "" {
		fields["description"] = d
	} else if d := view.Fields.Description[s.DefaultLocale]; d != "" {
		fields["description"] = d
	}
	if f, ok := view.Fields.File[locale]; ok {
		fields["file"] = f
	} else if f, ok := view.Fields.File[s.DefaultLocale]; ok {
		fields["file"] = f
	}
	return map[string]any{"sys": sys, "fields": fields}
}

// ResolveIncludes walks Link fields up to depth and returns unique includes.
func (s *Service) ResolveIncludes(entries []*model.Entry, locale string, depth int, published bool) (*model.Includes, error) {
	if depth <= 0 {
		return nil, nil
	}
	if depth > 10 {
		depth = 10
	}
	inc := &model.Includes{}
	seenEntry := map[string]bool{}
	seenAsset := map[string]bool{}
	for _, e := range entries {
		if published {
			e = publishedEntryView(e)
		}
		if err := s.walkLinks(e.Fields, locale, depth, published, seenEntry, seenAsset, inc); err != nil {
			return nil, err
		}
	}
	if len(inc.Entry) == 0 && len(inc.Asset) == 0 {
		return nil, nil
	}
	return inc, nil
}

func (s *Service) walkLinks(fields model.Fields, locale string, depth int, published bool, seenEntry, seenAsset map[string]bool, inc *model.Includes) error {
	if depth <= 0 {
		return nil
	}
	flat := model.FlattenFields(fields, locale, s.DefaultLocale)
	for _, val := range flat {
		links := collectLinks(val)
		for _, link := range links {
			switch link.Sys.LinkType {
			case model.LinkEntry:
				if seenEntry[link.Sys.ID] {
					continue
				}
				seenEntry[link.Sys.ID] = true
				e, err := s.Store.GetEntry(link.Sys.ID)
				if err != nil {
					continue
				}
				if published && e.Published == nil {
					continue
				}
				inc.Entry = append(inc.Entry, s.DeliveryEntry(e, locale, published))
				view := e
				if published {
					view = publishedEntryView(e)
				}
				if err := s.walkLinks(view.Fields, locale, depth-1, published, seenEntry, seenAsset, inc); err != nil {
					return err
				}
			case model.LinkAsset:
				if seenAsset[link.Sys.ID] {
					continue
				}
				seenAsset[link.Sys.ID] = true
				a, err := s.Store.GetAsset(link.Sys.ID)
				if err != nil {
					continue
				}
				if published && a.Published == nil {
					continue
				}
				inc.Asset = append(inc.Asset, s.DeliveryAsset(a, locale, published))
			}
		}
	}
	return nil
}

func collectLinks(val any) []model.Link {
	var out []model.Link
	switch v := val.(type) {
	case map[string]any:
		if link, ok := asLink(v); ok {
			out = append(out, link)
		}
	case []any:
		for _, item := range v {
			out = append(out, collectLinks(item)...)
		}
	}
	return out
}

func asLink(m map[string]any) (model.Link, bool) {
	sys, ok := m["sys"].(map[string]any)
	if !ok {
		return model.Link{}, false
	}
	if t, _ := sys["type"].(string); t != model.TypeLink {
		return model.Link{}, false
	}
	lt, _ := sys["linkType"].(string)
	id, _ := sys["id"].(string)
	if id == "" {
		return model.Link{}, false
	}
	return model.Link{Sys: model.LinkSys{Type: model.TypeLink, LinkType: lt, ID: id}}, true
}

// ParseQueryInt parses a query integer with a default.
func ParseQueryInt(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

// ManagementEntry renders an entry for the management API.
func ManagementEntry(e *model.Entry) map[string]any {
	return map[string]any{"sys": e.Sys, "fields": e.Fields}
}

// ManagementAsset renders an asset for the management API.
func ManagementAsset(a *model.Asset) map[string]any {
	return map[string]any{"sys": a.Sys, "fields": a.Fields}
}

// Collection wraps items in a Contentful-style array.
func Collection(items any, total, skip, limit int, includes any) model.Collection {
	if limit <= 0 {
		limit = 100
	}
	return model.Collection{
		Sys:      model.Sys{Type: model.TypeArray},
		Total:    total,
		Skip:     skip,
		Limit:    limit,
		Items:    items,
		Includes: includes,
	}
}

// FormatError turns a service error into a Contentful-style body.
func FormatError(err error) (int, model.ErrorBody) {
	status := 500
	code := "ServerError"
	msg := err.Error()
	if e, ok := err.(*Error); ok {
		status = e.Status
		code = e.Code
		msg = e.Message
	}
	return status, model.ErrorBody{
		Sys:     model.Sys{Type: "Error", ID: code},
		Message: msg,
	}
}

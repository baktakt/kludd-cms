// Package cms is the application service for content types, entries, and assets.
//
// HTTP handlers and the MCP server both call this package so validation,
// versioning, and publish semantics stay in one place.
package cms

import (
	"bytes"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/baktakt/kludd-cms/internal/id"
	"github.com/baktakt/kludd-cms/internal/imagepipe"
	"github.com/baktakt/kludd-cms/internal/model"
	"github.com/baktakt/kludd-cms/internal/storage"
)

// DefaultMaxImagePixels is the default source-image pixel cap (40 megapixels).
const DefaultMaxImagePixels int64 = 40_000_000

// Service coordinates stores and validation.
type Service struct {
	Store          storage.Store
	DefaultLocale  string
	MaxUpload      int64
	MaxImagePixels int64
	now            func() time.Time
}

// New returns a Service with UTC clock defaults.
func New(store storage.Store, locale string, maxUpload int64) *Service {
	if locale == "" {
		locale = "en-US"
	}
	if maxUpload <= 0 {
		maxUpload = 32 << 20
	}
	return &Service{
		Store:          store,
		DefaultLocale:  locale,
		MaxUpload:      maxUpload,
		MaxImagePixels: DefaultMaxImagePixels,
		now:            func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) stampSys(sys *model.Sys, typ, id string) {
	now := s.now()
	sys.Type = typ
	sys.ID = id
	sys.Space = model.SpaceLink()
	sys.Environment = model.EnvironmentLink()
	if sys.CreatedAt.IsZero() {
		sys.CreatedAt = now
	}
	sys.UpdatedAt = now
}

// CreateContentType inserts a new content type. If id is empty, one is generated.
func (s *Service) CreateContentType(ct *model.ContentType) (*model.ContentType, error) {
	if ct == nil {
		return nil, errBadRequest("content type body is required")
	}
	if ct.Sys.ID == "" {
		nid, err := id.New()
		if err != nil {
			return nil, err
		}
		ct.Sys.ID = nid
	}
	if _, err := s.Store.GetContentType(ct.Sys.ID); err == nil {
		return nil, errConflict(fmt.Sprintf("content type %q already exists", ct.Sys.ID))
	} else if !storage.IsNotFound(err) {
		return nil, err
	}
	if err := model.ValidateContentType(ct); err != nil {
		return nil, errInvalid(err.Error())
	}
	ct.Sys.Version = 1
	s.stampSys(&ct.Sys, model.TypeContentType, ct.Sys.ID)
	if err := s.Store.PutContentType(ct); err != nil {
		return nil, err
	}
	return s.Store.GetContentType(ct.Sys.ID)
}

// UpdateContentType replaces a content type. expectedVersion, when > 0, must match.
func (s *Service) UpdateContentType(id string, ct *model.ContentType, expectedVersion int) (*model.ContentType, error) {
	cur, err := s.Store.GetContentType(id)
	if err != nil {
		if storage.IsNotFound(err) {
			return nil, errNotFound("content type", id)
		}
		return nil, err
	}
	if expectedVersion > 0 && cur.Sys.Version != expectedVersion {
		return nil, errVersion(fmt.Sprintf("content type version is %d, got %d", cur.Sys.Version, expectedVersion))
	}
	ct.Sys.ID = id
	ct.Sys.CreatedAt = cur.Sys.CreatedAt
	ct.Sys.PublishedVersion = cur.Sys.PublishedVersion
	ct.Sys.PublishedAt = cur.Sys.PublishedAt
	ct.Sys.FirstPublishedAt = cur.Sys.FirstPublishedAt
	if err := model.ValidateContentType(ct); err != nil {
		return nil, errInvalid(err.Error())
	}
	ct.Sys.Version = cur.Sys.Version + 1
	s.stampSys(&ct.Sys, model.TypeContentType, id)
	if err := s.Store.PutContentType(ct); err != nil {
		return nil, err
	}
	return s.Store.GetContentType(id)
}

// GetContentType returns a content type by id.
func (s *Service) GetContentType(id string) (*model.ContentType, error) {
	ct, err := s.Store.GetContentType(id)
	if err != nil {
		if storage.IsNotFound(err) {
			return nil, errNotFound("content type", id)
		}
		return nil, err
	}
	return ct, nil
}

// ListContentTypes returns all content types sorted by id.
func (s *Service) ListContentTypes() ([]*model.ContentType, error) {
	list, err := s.Store.ListContentTypes()
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Sys.ID < list[j].Sys.ID })
	return list, nil
}

// DeleteContentType removes a content type if no entries use it.
func (s *Service) DeleteContentType(id string) error {
	if _, err := s.GetContentType(id); err != nil {
		return err
	}
	entries, err := s.Store.ListEntries()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Sys.ContentType != nil && e.Sys.ContentType.Sys.ID == id {
			return errConflict(fmt.Sprintf("content type %q is still used by entry %q", id, e.Sys.ID))
		}
	}
	if err := s.Store.DeleteContentType(id); err != nil {
		if storage.IsNotFound(err) {
			return errNotFound("content type", id)
		}
		return err
	}
	return nil
}

// PublishContentType marks the current content type version as published.
func (s *Service) PublishContentType(id string) (*model.ContentType, error) {
	ct, err := s.GetContentType(id)
	if err != nil {
		return nil, err
	}
	now := s.now()
	v := ct.Sys.Version
	ct.Sys.PublishedVersion = &v
	ct.Sys.PublishedAt = &now
	if ct.Sys.FirstPublishedAt == nil {
		ct.Sys.FirstPublishedAt = &now
	}
	ct.Sys.Version++
	ct.Sys.UpdatedAt = now
	if err := s.Store.PutContentType(ct); err != nil {
		return nil, err
	}
	return s.Store.GetContentType(id)
}

// CreateEntry inserts a draft entry for contentTypeID.
func (s *Service) CreateEntry(contentTypeID, entryID string, fields model.Fields) (*model.Entry, error) {
	ct, err := s.GetContentType(contentTypeID)
	if err != nil {
		return nil, err
	}
	if entryID == "" {
		nid, err := id.New()
		if err != nil {
			return nil, err
		}
		entryID = nid
	}
	if _, err := s.Store.GetEntry(entryID); err == nil {
		return nil, errConflict(fmt.Sprintf("entry %q already exists", entryID))
	} else if !storage.IsNotFound(err) {
		return nil, err
	}
	fields = model.NormalizeFields(ct, fields, s.DefaultLocale)
	if err := model.ValidateEntry(ct, fields, s.DefaultLocale, false); err != nil {
		return nil, errInvalid(err.Error())
	}
	e := &model.Entry{Fields: fields}
	e.Sys.Version = 1
	e.Sys.ContentType = model.NewLink(model.LinkContentType, contentTypeID)
	s.stampSys(&e.Sys, model.TypeEntry, entryID)
	if err := s.Store.PutEntry(e); err != nil {
		return nil, err
	}
	return s.Store.GetEntry(entryID)
}

// UpdateEntry replaces draft fields.
func (s *Service) UpdateEntry(entryID string, fields model.Fields, expectedVersion int) (*model.Entry, error) {
	e, err := s.Store.GetEntry(entryID)
	if err != nil {
		if storage.IsNotFound(err) {
			return nil, errNotFound("entry", entryID)
		}
		return nil, err
	}
	if expectedVersion > 0 && e.Sys.Version != expectedVersion {
		return nil, errVersion(fmt.Sprintf("entry version is %d, got %d", e.Sys.Version, expectedVersion))
	}
	ctID := ""
	if e.Sys.ContentType != nil {
		ctID = e.Sys.ContentType.Sys.ID
	}
	ct, err := s.GetContentType(ctID)
	if err != nil {
		return nil, err
	}
	fields = model.NormalizeFields(ct, fields, s.DefaultLocale)
	if err := model.ValidateEntry(ct, fields, s.DefaultLocale, false); err != nil {
		return nil, errInvalid(err.Error())
	}
	e.Fields = fields
	e.Sys.Version++
	e.Sys.UpdatedAt = s.now()
	if err := s.Store.PutEntry(e); err != nil {
		return nil, err
	}
	return s.Store.GetEntry(entryID)
}

// GetEntry returns the management (draft) view of an entry.
func (s *Service) GetEntry(entryID string) (*model.Entry, error) {
	e, err := s.Store.GetEntry(entryID)
	if err != nil {
		if storage.IsNotFound(err) {
			return nil, errNotFound("entry", entryID)
		}
		return nil, err
	}
	return e, nil
}

// DeleteEntry removes an entry.
func (s *Service) DeleteEntry(entryID string) error {
	if err := s.Store.DeleteEntry(entryID); err != nil {
		if storage.IsNotFound(err) {
			return errNotFound("entry", entryID)
		}
		return err
	}
	return nil
}

// PublishEntry validates required fields and snapshots the draft as published.
func (s *Service) PublishEntry(entryID string) (*model.Entry, error) {
	e, err := s.GetEntry(entryID)
	if err != nil {
		return nil, err
	}
	ctID := ""
	if e.Sys.ContentType != nil {
		ctID = e.Sys.ContentType.Sys.ID
	}
	ct, err := s.GetContentType(ctID)
	if err != nil {
		return nil, err
	}
	if err := model.ValidateEntry(ct, e.Fields, s.DefaultLocale, true); err != nil {
		return nil, errInvalid(err.Error())
	}
	now := s.now()
	e.Sys.Version++
	e.Sys.UpdatedAt = now
	pubVer := e.Sys.Version
	e.Sys.PublishedVersion = &pubVer
	e.Sys.PublishedAt = &now
	if e.Sys.FirstPublishedAt == nil {
		e.Sys.FirstPublishedAt = &now
	}
	snapSys := e.Sys
	e.Published = &model.EntrySnapshot{Sys: snapSys, Fields: cloneFieldsDeep(e.Fields)}
	if err := s.Store.PutEntry(e); err != nil {
		return nil, err
	}
	return s.Store.GetEntry(entryID)
}

// UnpublishEntry clears the published snapshot.
func (s *Service) UnpublishEntry(entryID string) (*model.Entry, error) {
	e, err := s.GetEntry(entryID)
	if err != nil {
		return nil, err
	}
	e.Published = nil
	e.Sys.PublishedVersion = nil
	e.Sys.PublishedAt = nil
	e.Sys.Version++
	e.Sys.UpdatedAt = s.now()
	if err := s.Store.PutEntry(e); err != nil {
		return nil, err
	}
	return s.Store.GetEntry(entryID)
}

// CreateAsset inserts asset metadata. The binary is uploaded separately.
func (s *Service) CreateAsset(assetID, title, description string) (*model.Asset, error) {
	if assetID == "" {
		nid, err := id.New()
		if err != nil {
			return nil, err
		}
		assetID = nid
	}
	if _, err := s.Store.GetAsset(assetID); err == nil {
		return nil, errConflict(fmt.Sprintf("asset %q already exists", assetID))
	} else if !storage.IsNotFound(err) {
		return nil, err
	}
	a := &model.Asset{
		Fields: model.AssetFields{
			Title:       map[string]string{},
			Description: map[string]string{},
			File:        map[string]model.AssetFile{},
		},
	}
	if title != "" {
		a.Fields.Title[s.DefaultLocale] = title
	}
	if description != "" {
		a.Fields.Description[s.DefaultLocale] = description
	}
	a.Sys.Version = 1
	s.stampSys(&a.Sys, model.TypeAsset, assetID)
	if err := s.Store.PutAsset(a); err != nil {
		return nil, err
	}
	return s.Store.GetAsset(assetID)
}

// GetAsset returns management asset metadata.
func (s *Service) GetAsset(assetID string) (*model.Asset, error) {
	a, err := s.Store.GetAsset(assetID)
	if err != nil {
		if storage.IsNotFound(err) {
			return nil, errNotFound("asset", assetID)
		}
		return nil, err
	}
	return a, nil
}

// ListAssets returns all assets sorted by id.
func (s *Service) ListAssets() ([]*model.Asset, error) {
	list, err := s.Store.ListAssets()
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Sys.ID < list[j].Sys.ID })
	return list, nil
}

// UpdateAsset updates title and description.
func (s *Service) UpdateAsset(assetID, title, description string, expectedVersion int) (*model.Asset, error) {
	a, err := s.GetAsset(assetID)
	if err != nil {
		return nil, err
	}
	if expectedVersion > 0 && a.Sys.Version != expectedVersion {
		return nil, errVersion(fmt.Sprintf("asset version is %d, got %d", a.Sys.Version, expectedVersion))
	}
	if a.Fields.Title == nil {
		a.Fields.Title = map[string]string{}
	}
	if a.Fields.Description == nil {
		a.Fields.Description = map[string]string{}
	}
	if title != "" {
		a.Fields.Title[s.DefaultLocale] = title
	}
	if description != "" {
		a.Fields.Description[s.DefaultLocale] = description
	}
	a.Sys.Version++
	a.Sys.UpdatedAt = s.now()
	if err := s.Store.PutAsset(a); err != nil {
		return nil, err
	}
	return s.Store.GetAsset(assetID)
}

// DeleteAsset removes metadata and the stored file.
func (s *Service) DeleteAsset(assetID string) error {
	if err := s.Store.DeleteAsset(assetID); err != nil {
		if storage.IsNotFound(err) {
			return errNotFound("asset", assetID)
		}
		return err
	}
	return nil
}

// UploadAssetFile stores the binary, records size and image dimensions, and bumps version.
func (s *Service) UploadAssetFile(assetID, fileName, contentType string, r io.Reader) (*model.Asset, error) {
	a, err := s.GetAsset(assetID)
	if err != nil {
		return nil, err
	}
	limited := io.LimitReader(r, s.MaxUpload+1)
	buf, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(buf)) > s.MaxUpload {
		return nil, errBadRequest(fmt.Sprintf("upload exceeds maximum of %d bytes", s.MaxUpload))
	}
	if contentType == "" {
		contentType = sniffContentType(buf)
	}
	file := model.AssetFile{
		URL:         "/assets/" + assetID + "/file",
		FileName:    fileName,
		ContentType: contentType,
		Details:     model.AssetDetails{Size: int64(len(buf))},
	}
	if looksLikeImage(contentType, buf) {
		cfg, _, err := imagepipe.Inspect(bytes.NewReader(buf))
		if err != nil {
			return nil, errBadRequest("invalid image: " + err.Error())
		}
		if err := imagepipe.CheckPixels(cfg, s.MaxImagePixels); err != nil {
			return nil, errBadRequest(err.Error())
		}
		file.Details.Image = &model.ImageDetails{Width: cfg.Width, Height: cfg.Height}
	}
	n, err := s.Store.PutAssetFile(assetID, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	file.Details.Size = n
	if a.Fields.File == nil {
		a.Fields.File = map[string]model.AssetFile{}
	}
	a.Fields.File[s.DefaultLocale] = file
	if a.Fields.Title == nil {
		a.Fields.Title = map[string]string{}
	}
	if a.Fields.Title[s.DefaultLocale] == "" && fileName != "" {
		a.Fields.Title[s.DefaultLocale] = fileName
	}
	a.Sys.Version++
	a.Sys.UpdatedAt = s.now()
	if err := s.Store.PutAsset(a); err != nil {
		return nil, err
	}
	return s.Store.GetAsset(assetID)
}

// PublishAsset publishes an asset that has an uploaded file.
func (s *Service) PublishAsset(assetID string) (*model.Asset, error) {
	a, err := s.GetAsset(assetID)
	if err != nil {
		return nil, err
	}
	if len(a.Fields.File) == 0 {
		return nil, errInvalid("asset has no uploaded file")
	}
	now := s.now()
	a.Sys.Version++
	a.Sys.UpdatedAt = now
	pubVer := a.Sys.Version
	a.Sys.PublishedVersion = &pubVer
	a.Sys.PublishedAt = &now
	if a.Sys.FirstPublishedAt == nil {
		a.Sys.FirstPublishedAt = &now
	}
	a.Published = &model.AssetSnapshot{Sys: a.Sys, Fields: a.Fields}
	if err := s.Store.SnapshotPublishedAssetFile(assetID); err != nil {
		return nil, err
	}
	if err := s.Store.PutAsset(a); err != nil {
		return nil, err
	}
	return s.Store.GetAsset(assetID)
}

// UnpublishAsset clears the published snapshot.
func (s *Service) UnpublishAsset(assetID string) (*model.Asset, error) {
	a, err := s.GetAsset(assetID)
	if err != nil {
		return nil, err
	}
	a.Published = nil
	a.Sys.PublishedVersion = nil
	a.Sys.PublishedAt = nil
	a.Sys.Version++
	a.Sys.UpdatedAt = s.now()
	if err := s.Store.PutAsset(a); err != nil {
		return nil, err
	}
	_ = s.Store.DeletePublishedAssetFile(assetID)
	return s.Store.GetAsset(assetID)
}

func looksLikeImage(contentType string, buf []byte) bool {
	if strings.HasPrefix(contentType, "image/") {
		return true
	}
	sniffed := sniffContentType(buf)
	return strings.HasPrefix(sniffed, "image/")
}

func sniffContentType(buf []byte) string {
	if len(buf) >= 3 && buf[0] == 0xff && buf[1] == 0xd8 && buf[2] == 0xff {
		return "image/jpeg"
	}
	if len(buf) >= 8 && string(buf[:8]) == "\x89PNG\r\n\x1a\n" {
		return "image/png"
	}
	if len(buf) >= 6 && (string(buf[:6]) == "GIF87a" || string(buf[:6]) == "GIF89a") {
		return "image/gif"
	}
	return "application/octet-stream"
}

func cloneFieldsDeep(in model.Fields) model.Fields {
	if in == nil {
		return model.Fields{}
	}
	out := make(model.Fields, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

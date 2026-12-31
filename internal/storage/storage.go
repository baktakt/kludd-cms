// Package storage defines the persistence interface used by kludd-cms.
//
// Implementations must be safe for concurrent use. The default implementation
// lives in storage/filestore.
package storage

import (
	"io"

	"github.com/baktakt/kludd-cms/internal/model"
)

// Store persists content types, entries, assets, and asset binaries.
type Store interface {
	PutContentType(ct *model.ContentType) error
	GetContentType(id string) (*model.ContentType, error)
	ListContentTypes() ([]*model.ContentType, error)
	DeleteContentType(id string) error

	PutEntry(e *model.Entry) error
	GetEntry(id string) (*model.Entry, error)
	ListEntries() ([]*model.Entry, error)
	DeleteEntry(id string) error

	PutAsset(a *model.Asset) error
	GetAsset(id string) (*model.Asset, error)
	ListAssets() ([]*model.Asset, error)
	DeleteAsset(id string) error

	PutAssetFile(id string, r io.Reader) (int64, error)
	OpenAssetFile(id string) (io.ReadCloser, error)
	DeleteAssetFile(id string) error

	// SnapshotPublishedAssetFile copies the current draft binary to the
	// published slot so later draft uploads cannot change delivery bytes.
	SnapshotPublishedAssetFile(id string) error
	OpenPublishedAssetFile(id string) (io.ReadCloser, error)
	DeletePublishedAssetFile(id string) error

	DataDir() string
	Close() error
}

// ErrNotFound is returned when a resource does not exist.
type ErrNotFound struct {
	Kind string
	ID   string
}

func (e ErrNotFound) Error() string {
	return e.Kind + " " + e.ID + " not found"
}

// IsNotFound reports whether err is a missing-resource error.
func IsNotFound(err error) bool {
	_, ok := err.(ErrNotFound)
	return ok
}

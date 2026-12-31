// Package filestore is the default Store: JSON snapshots on disk, an
// append-only mutation log, and an in-memory index rebuilt at startup.
//
// Each resource is a single JSON file written with the write-temp-fsync-rename
// pattern so a crash cannot leave a half-written snapshot. After a successful
// snapshot the mutation is appended to journal.log. On open, snapshots are
// loaded into memory; the journal is an audit trail and a future recovery
// source, not the read path.
package filestore

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/baktakt/kludd-cms/internal/model"
	"github.com/baktakt/kludd-cms/internal/storage"
)

// Store is a file-backed storage.Store.
type Store struct {
	dir string

	mu           sync.RWMutex
	contentTypes map[string]*model.ContentType
	entries      map[string]*model.Entry
	assets       map[string]*model.Asset

	journal *os.File
}

type journalRecord struct {
	Time time.Time `json:"time"`
	Op   string    `json:"op"`
	Kind string    `json:"kind"`
	ID   string    `json:"id"`
}

// Open creates or loads a store rooted at dir.
func Open(dir string) (*Store, error) {
	if dir == "" {
		return nil, fmt.Errorf("data directory is required")
	}
	for _, sub := range []string{"content_types", "entries", "assets", "files", "cache/images"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", sub, err)
		}
	}
	jf, err := os.OpenFile(filepath.Join(dir, "journal.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open journal: %w", err)
	}
	s := &Store{
		dir:          dir,
		contentTypes: map[string]*model.ContentType{},
		entries:      map[string]*model.Entry{},
		assets:       map[string]*model.Asset{},
		journal:      jf,
	}
	if err := s.loadAll(); err != nil {
		jf.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) DataDir() string { return s.dir }

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.journal != nil {
		err := s.journal.Close()
		s.journal = nil
		return err
	}
	return nil
}

func (s *Store) loadAll() error {
	if err := loadDir(filepath.Join(s.dir, "content_types"), func(path string) error {
		var ct model.ContentType
		if err := readJSON(path, &ct); err != nil {
			return err
		}
		s.contentTypes[ct.Sys.ID] = &ct
		return nil
	}); err != nil {
		return err
	}
	if err := loadDir(filepath.Join(s.dir, "entries"), func(path string) error {
		var rec entryRecord
		if err := readJSON(path, &rec); err != nil {
			return err
		}
		s.entries[rec.Sys.ID] = rec.toEntry()
		return nil
	}); err != nil {
		return err
	}
	return loadDir(filepath.Join(s.dir, "assets"), func(path string) error {
		var rec assetRecord
		if err := readJSON(path, &rec); err != nil {
			return err
		}
		s.assets[rec.Sys.ID] = rec.toAsset()
		return nil
	})
}

func loadDir(dir string, fn func(string) error) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		if err := fn(filepath.Join(dir, e.Name())); err != nil {
			return fmt.Errorf("load %s: %w", e.Name(), err)
		}
	}
	return nil
}

type entryRecord struct {
	Sys       model.Sys            `json:"sys"`
	Fields    model.Fields         `json:"fields"`
	Published *model.EntrySnapshot `json:"published,omitempty"`
}

func (r entryRecord) toEntry() *model.Entry {
	return &model.Entry{Sys: r.Sys, Fields: r.Fields, Published: r.Published}
}

func entryToRecord(e *model.Entry) entryRecord {
	return entryRecord{Sys: e.Sys, Fields: e.Fields, Published: e.Published}
}

type assetRecord struct {
	Sys       model.Sys            `json:"sys"`
	Fields    model.AssetFields    `json:"fields"`
	Published *model.AssetSnapshot `json:"published,omitempty"`
}

func (r assetRecord) toAsset() *model.Asset {
	return &model.Asset{Sys: r.Sys, Fields: r.Fields, Published: r.Published}
}

func assetToRecord(a *model.Asset) assetRecord {
	return assetRecord{Sys: a.Sys, Fields: a.Fields, Published: a.Published}
}

func (s *Store) PutContentType(ct *model.ContentType) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := cloneContentType(ct)
	if err := writeJSONAtomic(filepath.Join(s.dir, "content_types", ct.Sys.ID+".json"), cp); err != nil {
		return err
	}
	s.contentTypes[ct.Sys.ID] = cp
	return s.appendJournal("put", "content_type", ct.Sys.ID)
}

func (s *Store) GetContentType(id string) (*model.ContentType, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ct, ok := s.contentTypes[id]
	if !ok {
		return nil, storage.ErrNotFound{Kind: "content type", ID: id}
	}
	return cloneContentType(ct), nil
}

func (s *Store) ListContentTypes() ([]*model.ContentType, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.ContentType, 0, len(s.contentTypes))
	for _, ct := range s.contentTypes {
		out = append(out, cloneContentType(ct))
	}
	return out, nil
}

func (s *Store) DeleteContentType(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.contentTypes[id]; !ok {
		return storage.ErrNotFound{Kind: "content type", ID: id}
	}
	if err := os.Remove(filepath.Join(s.dir, "content_types", id+".json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	delete(s.contentTypes, id)
	return s.appendJournal("delete", "content_type", id)
}

func (s *Store) PutEntry(e *model.Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := cloneEntry(e)
	if err := writeJSONAtomic(filepath.Join(s.dir, "entries", e.Sys.ID+".json"), entryToRecord(cp)); err != nil {
		return err
	}
	s.entries[e.Sys.ID] = cp
	return s.appendJournal("put", "entry", e.Sys.ID)
}

func (s *Store) GetEntry(id string) (*model.Entry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.entries[id]
	if !ok {
		return nil, storage.ErrNotFound{Kind: "entry", ID: id}
	}
	return cloneEntry(e), nil
}

func (s *Store) ListEntries() ([]*model.Entry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Entry, 0, len(s.entries))
	for _, e := range s.entries {
		out = append(out, cloneEntry(e))
	}
	return out, nil
}

func (s *Store) DeleteEntry(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[id]; !ok {
		return storage.ErrNotFound{Kind: "entry", ID: id}
	}
	if err := os.Remove(filepath.Join(s.dir, "entries", id+".json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	delete(s.entries, id)
	return s.appendJournal("delete", "entry", id)
}

func (s *Store) PutAsset(a *model.Asset) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := cloneAsset(a)
	if err := writeJSONAtomic(filepath.Join(s.dir, "assets", a.Sys.ID+".json"), assetToRecord(cp)); err != nil {
		return err
	}
	s.assets[a.Sys.ID] = cp
	return s.appendJournal("put", "asset", a.Sys.ID)
}

func (s *Store) GetAsset(id string) (*model.Asset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.assets[id]
	if !ok {
		return nil, storage.ErrNotFound{Kind: "asset", ID: id}
	}
	return cloneAsset(a), nil
}

func (s *Store) ListAssets() ([]*model.Asset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Asset, 0, len(s.assets))
	for _, a := range s.assets {
		out = append(out, cloneAsset(a))
	}
	return out, nil
}

func (s *Store) DeleteAsset(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.assets[id]; !ok {
		return storage.ErrNotFound{Kind: "asset", ID: id}
	}
	if err := os.Remove(filepath.Join(s.dir, "assets", id+".json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = os.Remove(filepath.Join(s.dir, "files", id))
	_ = os.Remove(filepath.Join(s.dir, "files", id+".published"))
	delete(s.assets, id)
	return s.appendJournal("delete", "asset", id)
}

func (s *Store) PutAssetFile(id string, r io.Reader) (int64, error) {
	path := filepath.Join(s.dir, "files", id)
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	n, copyErr := io.Copy(f, r)
	syncErr := f.Sync()
	closeErr := f.Close()
	if copyErr != nil {
		os.Remove(tmp)
		return 0, copyErr
	}
	if syncErr != nil {
		os.Remove(tmp)
		return 0, syncErr
	}
	if closeErr != nil {
		os.Remove(tmp)
		return 0, closeErr
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return 0, err
	}
	return n, nil
}

func (s *Store) OpenAssetFile(id string) (io.ReadCloser, error) {
	f, err := os.Open(filepath.Join(s.dir, "files", id))
	if os.IsNotExist(err) {
		return nil, storage.ErrNotFound{Kind: "asset file", ID: id}
	}
	return f, err
}

func (s *Store) DeleteAssetFile(id string) error {
	err := os.Remove(filepath.Join(s.dir, "files", id))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *Store) SnapshotPublishedAssetFile(id string) error {
	src := filepath.Join(s.dir, "files", id)
	dst := filepath.Join(s.dir, "files", id+".published")
	in, err := os.Open(src)
	if err != nil {
		if os.IsNotExist(err) {
			return storage.ErrNotFound{Kind: "asset file", ID: id}
		}
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	syncErr := out.Sync()
	closeErr := out.Close()
	if copyErr != nil {
		os.Remove(tmp)
		return copyErr
	}
	if syncErr != nil {
		os.Remove(tmp)
		return syncErr
	}
	if closeErr != nil {
		os.Remove(tmp)
		return closeErr
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func (s *Store) OpenPublishedAssetFile(id string) (io.ReadCloser, error) {
	f, err := os.Open(filepath.Join(s.dir, "files", id+".published"))
	if err == nil {
		return f, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	// Older data directories published before the snapshot file existed.
	return s.OpenAssetFile(id)
}

func (s *Store) DeletePublishedAssetFile(id string) error {
	err := os.Remove(filepath.Join(s.dir, "files", id+".published"))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *Store) appendJournal(op, kind, id string) error {
	if s.journal == nil {
		return nil
	}
	rec := journalRecord{Time: time.Now().UTC(), Op: op, Kind: kind, ID: id}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if _, err := s.journal.Write(b); err != nil {
		return err
	}
	return s.journal.Sync()
}

func writeJSONAtomic(path string, v any) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return syncDir(filepath.Dir(path))
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func cloneContentType(ct *model.ContentType) *model.ContentType {
	var out model.ContentType
	mustClone(ct, &out)
	return &out
}

func cloneEntry(e *model.Entry) *model.Entry {
	var out entryRecord
	mustClone(entryToRecord(e), &out)
	return out.toEntry()
}

func cloneAsset(a *model.Asset) *model.Asset {
	var out assetRecord
	mustClone(assetToRecord(a), &out)
	return out.toAsset()
}

func mustClone(in, out any) {
	b, err := json.Marshal(in)
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		panic(err)
	}
}

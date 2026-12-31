package filestore

import (
	"bytes"
	"io"
	"path/filepath"
	"testing"

	"github.com/baktakt/kludd-cms/internal/model"
	"github.com/baktakt/kludd-cms/internal/storage"
)

func TestRoundTripAndReload(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ct := &model.ContentType{Sys: model.Sys{ID: "page", Type: model.TypeContentType, Version: 1}, Name: "Page", Fields: []model.Field{{ID: "title", Name: "Title", Type: model.FieldSymbol}}}
	if err := s.PutContentType(ct); err != nil {
		t.Fatal(err)
	}
	e := &model.Entry{Sys: model.Sys{ID: "e1", Type: model.TypeEntry, Version: 1, ContentType: model.NewLink(model.LinkContentType, "page")}, Fields: model.Fields{"title": map[string]any{"en-US": "Hi"}}}
	if err := s.PutEntry(e); err != nil {
		t.Fatal(err)
	}
	a := &model.Asset{Sys: model.Sys{ID: "a1", Type: model.TypeAsset, Version: 1}, Fields: model.AssetFields{Title: map[string]string{"en-US": "Logo"}}}
	if err := s.PutAsset(a); err != nil {
		t.Fatal(err)
	}
	n, err := s.PutAssetFile("a1", bytes.NewReader([]byte("hello")))
	if err != nil || n != 5 {
		t.Fatalf("put file: n=%d err=%v", n, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	got, err := s2.GetContentType("page")
	if err != nil || got.Name != "Page" {
		t.Fatalf("reload content type: %+v %v", got, err)
	}
	ge, err := s2.GetEntry("e1")
	if err != nil || ge.Sys.ID != "e1" {
		t.Fatalf("reload entry: %+v %v", ge, err)
	}
	f, err := s2.OpenAssetFile("a1")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	if string(b) != "hello" {
		t.Fatalf("file contents %q", b)
	}
	if _, err := s2.GetEntry("missing"); !storage.IsNotFound(err) {
		t.Fatalf("expected not found, got %v", err)
	}
	if _, err := filepath.Glob(filepath.Join(dir, "journal.log")); err != nil {
		t.Fatal(err)
	}
}

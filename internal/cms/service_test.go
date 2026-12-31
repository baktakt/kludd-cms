package cms

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/baktakt/kludd-cms/internal/model"
	"github.com/baktakt/kludd-cms/internal/storage/filestore"
)

func testService(t *testing.T) *Service {
	t.Helper()
	st, err := filestore.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st, "en-US", 1<<20)
}

func TestEntryPublishAndQuery(t *testing.T) {
	s := testService(t)
	_, err := s.CreateContentType(&model.ContentType{
		Sys: model.Sys{ID: "post"}, Name: "Post", DisplayField: "title",
		Fields: []model.Field{{ID: "title", Name: "Title", Type: model.FieldSymbol, Required: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.CreateEntry("post", "hello", model.Fields{"title": "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	list, total, err := s.ListEntries(EntryQuery{PublishedOnly: true, ContentType: "post"})
	if err != nil || total != 0 || len(list) != 0 {
		t.Fatalf("unpublished should be hidden: total=%d err=%v", total, err)
	}
	if _, err := s.PublishEntry(e.Sys.ID); err != nil {
		t.Fatal(err)
	}
	list, total, err = s.ListEntries(EntryQuery{PublishedOnly: true, Filters: map[string]string{"title": "Hello"}})
	if err != nil || total != 1 {
		t.Fatalf("published query: total=%d err=%v", total, err)
	}
	if _, err := s.UnpublishEntry(e.Sys.ID); err != nil {
		t.Fatal(err)
	}
	_, total, _ = s.ListEntries(EntryQuery{PublishedOnly: true})
	if total != 0 {
		t.Fatalf("expected 0 after unpublish, got %d", total)
	}
}

func TestAssetUpload(t *testing.T) {
	s := testService(t)
	a, err := s.CreateAsset("logo", "Logo", "")
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 4))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	a, err = s.UploadAssetFile(a.Sys.ID, "logo.png", "image/png", bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	file := a.Fields.File["en-US"]
	if file.Details.Image == nil || file.Details.Image.Width != 8 {
		t.Fatalf("image details: %+v", file.Details)
	}
	if _, err := s.PublishAsset(a.Sys.ID); err != nil {
		t.Fatal(err)
	}
}

func TestUploadRejectsPixelBomb(t *testing.T) {
	s := testService(t)
	s.MaxImagePixels = 16
	a, err := s.CreateAsset("bomb", "Bomb", "")
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 4))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UploadAssetFile(a.Sys.ID, "bomb.png", "image/png", bytes.NewReader(buf.Bytes())); err == nil {
		t.Fatal("expected pixel limit rejection")
	}
}

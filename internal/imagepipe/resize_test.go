package imagepipe

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestResizeAndCache(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			src.Set(x, y, color.RGBA{uint8(x * 6), uint8(y * 12), 80, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	res, err := Transform(bytes.NewReader(buf.Bytes()), Options{Width: 10, Height: 10, Fit: "contain", Format: "png"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 10 || res.Height != 5 {
		t.Fatalf("contain size %dx%d", res.Width, res.Height)
	}
	cover, err := Transform(bytes.NewReader(buf.Bytes()), Options{Width: 10, Height: 10, Fit: "cover", Format: "jpeg", Quality: 80})
	if err != nil {
		t.Fatal(err)
	}
	if cover.Width != 10 || cover.Height != 10 || cover.ContentType != "image/jpeg" {
		t.Fatalf("cover: %+v", cover)
	}
	c := &Cache{Dir: t.TempDir()}
	key := Key("img", 1, Options{Width: 10, Format: "png"})
	if err := c.Put(key, res.Data); err != nil {
		t.Fatal(err)
	}
	got, ok := c.Get(key)
	if !ok || len(got) != len(res.Data) {
		t.Fatal("cache miss")
	}
	if KeyMode("img", 1, "preview", Options{Width: 10, Format: "png"}) == key {
		t.Fatal("preview and published cache keys must differ")
	}
}

func TestRejectsOversizedConfig(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 20, 20))
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	_, err := TransformLimit(bytes.NewReader(buf.Bytes()), Options{Width: 4, Format: "png"}, 100)
	if err == nil {
		t.Fatal("expected pixel limit error")
	}
	cfg, _, err := Inspect(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckPixels(cfg, 100); err == nil {
		t.Fatal("expected CheckPixels to reject 400 pixels")
	}
}

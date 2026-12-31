// Package imagepipe decodes, resizes, and re-encodes images using only the
// Go standard library. Transformed variants are cached on disk.
//
// The standard library can decode JPEG, PNG, and GIF, and can encode JPEG and
// PNG. There is no WebP or AVIF encoder in the standard library.
package imagepipe

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"strings"
)

// Options controls an on-the-fly transform.
type Options struct {
	Width   int
	Height  int
	Fit     string // contain, cover, fill
	Format  string // jpeg, png, or empty to keep a compatible default
	Quality int    // JPEG quality 1-100
}

// NeedsTransform reports whether any option would change the original bytes.
func (o Options) NeedsTransform() bool {
	return o.Width > 0 || o.Height > 0 || o.Format != "" || (o.Quality > 0 && o.Quality != 85)
}

// Result is an encoded image.
type Result struct {
	Data        []byte
	ContentType string
	Width       int
	Height      int
}

// DefaultMaxPixels is the default source dimension cap used when a caller
// does not pass an explicit limit (40 megapixels).
const DefaultMaxPixels int64 = 40_000_000

// Inspect reads image dimensions without decoding pixel data.
func Inspect(src io.Reader) (image.Config, string, error) {
	cfg, format, err := image.DecodeConfig(src)
	if err != nil {
		return image.Config{}, "", fmt.Errorf("decode image config: %w", err)
	}
	return cfg, format, nil
}

// CheckPixels rejects images whose width*height exceeds maxPixels.
// A maxPixels value <= 0 disables the check.
func CheckPixels(cfg image.Config, maxPixels int64) error {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return fmt.Errorf("invalid image dimensions %dx%d", cfg.Width, cfg.Height)
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if maxPixels > 0 && pixels > maxPixels {
		return fmt.Errorf("image has %d pixels, limit is %d", pixels, maxPixels)
	}
	return nil
}

// Transform decodes src, applies opts, and encodes the result.
// Source dimensions are checked against DefaultMaxPixels before the full decode.
func Transform(src io.Reader, opts Options) (*Result, error) {
	return TransformLimit(src, opts, DefaultMaxPixels)
}

// TransformLimit is Transform with an explicit source pixel cap.
func TransformLimit(src io.Reader, opts Options, maxPixels int64) (*Result, error) {
	raw, err := io.ReadAll(src)
	if err != nil {
		return nil, fmt.Errorf("read image: %w", err)
	}
	cfg, _, err := Inspect(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if err := CheckPixels(cfg, maxPixels); err != nil {
		return nil, err
	}
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	bounds := img.Bounds()
	sw, sh := bounds.Dx(), bounds.Dy()
	dw, dh := targetSize(sw, sh, opts)
	fit := strings.ToLower(opts.Fit)
	if fit == "" {
		fit = "contain"
	}

	var out image.Image
	switch fit {
	case "fill":
		out = resizeBilinear(img, dw, dh)
	case "cover":
		out = cover(img, dw, dh)
	default:
		out = resizeBilinear(img, dw, dh)
	}

	encFormat := strings.ToLower(opts.Format)
	if encFormat == "" {
		if format == "png" {
			encFormat = "png"
		} else {
			encFormat = "jpeg"
		}
	}
	quality := opts.Quality
	if quality <= 0 {
		quality = 85
	}
	if quality > 100 {
		quality = 100
	}

	var buf bytes.Buffer
	var ctype string
	switch encFormat {
	case "png":
		if err := png.Encode(&buf, out); err != nil {
			return nil, err
		}
		ctype = "image/png"
	case "jpeg", "jpg":
		rgba := toRGBA(out)
		if err := jpeg.Encode(&buf, rgba, &jpeg.Options{Quality: quality}); err != nil {
			return nil, err
		}
		ctype = "image/jpeg"
	default:
		return nil, fmt.Errorf("unsupported format %q (stdlib supports jpeg and png)", encFormat)
	}
	ob := out.Bounds()
	return &Result{Data: buf.Bytes(), ContentType: ctype, Width: ob.Dx(), Height: ob.Dy()}, nil
}

func targetSize(sw, sh int, opts Options) (int, int) {
	w, h := opts.Width, opts.Height
	if w <= 0 && h <= 0 {
		return sw, sh
	}
	if w <= 0 {
		w = int(math.Round(float64(sw) * float64(h) / float64(sh)))
	}
	if h <= 0 {
		h = int(math.Round(float64(sh) * float64(w) / float64(sw)))
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w > 4096 {
		w = 4096
	}
	if h > 4096 {
		h = 4096
	}
	fit := strings.ToLower(opts.Fit)
	if fit == "" || fit == "contain" {
		// Fit inside the box while preserving aspect ratio.
		scale := math.Min(float64(w)/float64(sw), float64(h)/float64(sh))
		if opts.Width <= 0 || opts.Height <= 0 {
			scale = math.Min(scale, 1) // do not upscale when only one dimension is set? keep requested size
			if opts.Width > 0 && opts.Height <= 0 {
				return w, h
			}
			if opts.Height > 0 && opts.Width <= 0 {
				return w, h
			}
		}
		nw := int(math.Round(float64(sw) * scale))
		nh := int(math.Round(float64(sh) * scale))
		if nw < 1 {
			nw = 1
		}
		if nh < 1 {
			nh = 1
		}
		return nw, nh
	}
	return w, h
}

func cover(src image.Image, dw, dh int) image.Image {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	scale := math.Max(float64(dw)/float64(sw), float64(dh)/float64(sh))
	rw := int(math.Round(float64(sw) * scale))
	rh := int(math.Round(float64(sh) * scale))
	if rw < 1 {
		rw = 1
	}
	if rh < 1 {
		rh = 1
	}
	resized := resizeBilinear(src, rw, rh)
	x0 := (rw - dw) / 2
	y0 := (rh - dh) / 2
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	draw.Draw(dst, dst.Bounds(), resized, image.Pt(x0, y0), draw.Src)
	return dst
}

func resizeBilinear(src image.Image, dw, dh int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	if dw == sw && dh == sh {
		draw.Draw(dst, dst.Bounds(), src, sb.Min, draw.Src)
		return dst
	}
	if sw == 0 || sh == 0 {
		return dst
	}
	xRatio := float64(sw) / float64(dw)
	yRatio := float64(sh) / float64(dh)
	for y := 0; y < dh; y++ {
		sy := (float64(y)+0.5)*yRatio - 0.5
		y0 := int(math.Floor(sy))
		y1 := y0 + 1
		fy := sy - float64(y0)
		if y0 < 0 {
			y0 = 0
		}
		if y1 >= sh {
			y1 = sh - 1
		}
		for x := 0; x < dw; x++ {
			sx := (float64(x)+0.5)*xRatio - 0.5
			x0 := int(math.Floor(sx))
			x1 := x0 + 1
			fx := sx - float64(x0)
			if x0 < 0 {
				x0 = 0
			}
			if x1 >= sw {
				x1 = sw - 1
			}
			c00 := src.At(sb.Min.X+x0, sb.Min.Y+y0)
			c10 := src.At(sb.Min.X+x1, sb.Min.Y+y0)
			c01 := src.At(sb.Min.X+x0, sb.Min.Y+y1)
			c11 := src.At(sb.Min.X+x1, sb.Min.Y+y1)
			dst.Set(x, y, lerp2(c00, c10, c01, c11, fx, fy))
		}
	}
	return dst
}

func lerp2(c00, c10, c01, c11 color.Color, fx, fy float64) color.RGBA {
	r00, g00, b00, a00 := c00.RGBA()
	r10, g10, b10, a10 := c10.RGBA()
	r01, g01, b01, a01 := c01.RGBA()
	r11, g11, b11, a11 := c11.RGBA()
	r := bilerp(r00, r10, r01, r11, fx, fy)
	g := bilerp(g00, g10, g01, g11, fx, fy)
	b := bilerp(b00, b10, b01, b11, fx, fy)
	a := bilerp(a00, a10, a01, a11, fx, fy)
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

func bilerp(c00, c10, c01, c11 uint32, fx, fy float64) uint32 {
	top := float64(c00)*(1-fx) + float64(c10)*fx
	bot := float64(c01)*(1-fx) + float64(c11)*fx
	return uint32(top*(1-fy) + bot*fy)
}

func toRGBA(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok {
		return r
	}
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

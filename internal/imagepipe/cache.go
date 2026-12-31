package imagepipe

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// Cache stores transformed variants under dir.
type Cache struct {
	Dir string
}

// Key returns a stable cache filename for an asset version and options.
func Key(assetID string, version int, opts Options) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%d|%d|%d|%s|%s|%d", assetID, version, opts.Width, opts.Height, opts.Fit, opts.Format, opts.Quality)
	sum := hex.EncodeToString(h.Sum(nil))
	ext := ".bin"
	switch opts.Format {
	case "png":
		ext = ".png"
	case "jpeg", "jpg":
		ext = ".jpg"
	}
	return sum + ext
}

// Get returns cached bytes if present.
func (c *Cache) Get(key string) ([]byte, bool) {
	if c == nil || c.Dir == "" {
		return nil, false
	}
	b, err := os.ReadFile(filepath.Join(c.Dir, key))
	if err != nil {
		return nil, false
	}
	return b, true
}

// Put writes a cache entry using a temp file and rename.
func (c *Cache) Put(key string, data []byte) error {
	if c == nil || c.Dir == "" {
		return nil
	}
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(c.Dir, key)
	tmp := path + ".tmp." + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Package config loads kludd-cms settings from flags and environment variables.
//
// Environment variables use the KLUDD_ prefix. Flags override environment values.
package config

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	EnvDataDir                  = "KLUDD_DATA_DIR"
	EnvAddr                     = "KLUDD_ADDR"
	EnvAPIKey                   = "KLUDD_API_KEY"
	EnvDeliveryKey              = "KLUDD_DELIVERY_KEY"
	EnvPreviewKey               = "KLUDD_PREVIEW_KEY"
	EnvLocale                   = "KLUDD_DEFAULT_LOCALE"
	EnvMaxUpload                = "KLUDD_MAX_UPLOAD_BYTES"
	EnvMaxImagePixels           = "KLUDD_MAX_IMAGE_PIXELS"
	DefaultAddr                 = "127.0.0.1:8080"
	DefaultDataDir              = "./data"
	DefaultLocale               = "en-US"
	DefaultMaxBytes             = 32 << 20 // 32 MiB
	DefaultMaxImagePixels int64 = 40_000_000
)

// Config holds process-wide settings for serve and mcp.
type Config struct {
	DataDir        string
	Addr           string
	APIKey         string
	DeliveryKey    string
	PreviewKey     string
	DefaultLocale  string
	MaxUploadBytes int64
	MaxImagePixels int64
}

// FromEnv returns a Config populated from environment variables and defaults.
func FromEnv() Config {
	c := Config{
		DataDir:        envOr(EnvDataDir, DefaultDataDir),
		Addr:           envOr(EnvAddr, DefaultAddr),
		APIKey:         os.Getenv(EnvAPIKey),
		DeliveryKey:    os.Getenv(EnvDeliveryKey),
		PreviewKey:     os.Getenv(EnvPreviewKey),
		DefaultLocale:  envOr(EnvLocale, DefaultLocale),
		MaxUploadBytes: DefaultMaxBytes,
		MaxImagePixels: DefaultMaxImagePixels,
	}
	if v := os.Getenv(EnvMaxUpload); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			c.MaxUploadBytes = n
		}
	}
	if v := os.Getenv(EnvMaxImagePixels); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			c.MaxImagePixels = n
		}
	}
	return c
}

// BindServeFlags registers serve flags on fs and returns a pointer to the config
// that will be filled after fs.Parse.
func BindServeFlags(fs *flag.FlagSet, c *Config) {
	fs.StringVar(&c.DataDir, "data-dir", c.DataDir, "directory for content, assets, and caches")
	fs.StringVar(&c.Addr, "addr", c.Addr, "HTTP listen address")
	fs.StringVar(&c.APIKey, "api-key", c.APIKey, "management API key (required for writes)")
	fs.StringVar(&c.DeliveryKey, "delivery-key", c.DeliveryKey, "optional delivery API key; empty allows public reads")
	fs.StringVar(&c.PreviewKey, "preview-key", c.PreviewKey, "optional preview API key; defaults to the management key")
	fs.StringVar(&c.DefaultLocale, "locale", c.DefaultLocale, "default locale for localized fields")
	fs.Int64Var(&c.MaxUploadBytes, "max-upload-bytes", c.MaxUploadBytes, "maximum asset upload size in bytes")
	fs.Int64Var(&c.MaxImagePixels, "max-image-pixels", c.MaxImagePixels, "maximum source image pixels (width*height)")
}

// BindMCPFlags registers flags used by the stdio MCP server.
func BindMCPFlags(fs *flag.FlagSet, c *Config) {
	fs.StringVar(&c.DataDir, "data-dir", c.DataDir, "directory for content, assets, and caches")
	fs.StringVar(&c.DefaultLocale, "locale", c.DefaultLocale, "default locale for localized fields")
	fs.Int64Var(&c.MaxUploadBytes, "max-upload-bytes", c.MaxUploadBytes, "maximum asset upload size in bytes")
	fs.Int64Var(&c.MaxImagePixels, "max-image-pixels", c.MaxImagePixels, "maximum source image pixels (width*height)")
}

// ValidateServe checks that serve has the minimum required settings.
func (c Config) ValidateServe() error {
	if strings.TrimSpace(c.DataDir) == "" {
		return fmt.Errorf("data directory is required")
	}
	if strings.TrimSpace(c.Addr) == "" {
		return fmt.Errorf("listen address is required")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		return fmt.Errorf("management API key is required (set --api-key or %s)", EnvAPIKey)
	}
	if c.MaxUploadBytes <= 0 {
		return fmt.Errorf("max upload bytes must be positive")
	}
	if c.MaxImagePixels <= 0 {
		return fmt.Errorf("max image pixels must be positive")
	}
	if strings.TrimSpace(c.DefaultLocale) == "" {
		return fmt.Errorf("default locale is required")
	}
	return nil
}

// PreviewToken returns the key accepted by the preview API.
func (c Config) PreviewToken() string {
	if strings.TrimSpace(c.PreviewKey) != "" {
		return c.PreviewKey
	}
	return c.APIKey
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// Command kludd is the single-binary entrypoint for kludd-cms.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/baktakt/kludd-cms/internal/cms"
	"github.com/baktakt/kludd-cms/internal/config"
	"github.com/baktakt/kludd-cms/internal/httpapi"
	"github.com/baktakt/kludd-cms/internal/imagepipe"
	"github.com/baktakt/kludd-cms/internal/mcp"
	"github.com/baktakt/kludd-cms/internal/storage/filestore"
)

// Version is overridden at build time with -ldflags.
var Version = "0.1.0"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "serve":
		os.Exit(runServe(os.Args[2:]))
	case "mcp":
		os.Exit(runMCP(os.Args[2:]))
	case "version":
		fmt.Printf("kludd %s\n", Version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `kludd — headless CMS

Usage:
  kludd serve [flags]   Start the HTTP server
  kludd mcp [flags]     Run the MCP server on stdio
  kludd version         Print the version
  kludd help            Show this help

Environment:
  KLUDD_DATA_DIR         Data directory (default ./data)
  KLUDD_ADDR             Listen address (default 127.0.0.1:8080)
  KLUDD_API_KEY          Management API key
  KLUDD_DELIVERY_KEY     Optional delivery API key
  KLUDD_PREVIEW_KEY      Optional preview API key
  KLUDD_DEFAULT_LOCALE   Default locale (default en-US)
  KLUDD_MAX_UPLOAD_BYTES Maximum upload size
  KLUDD_MAX_IMAGE_PIXELS Maximum source image pixels (default 40000000)

`)
}

func runServe(args []string) int {
	cfg := config.FromEnv()
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	config.BindServeFlags(fs, &cfg)
	_ = fs.Parse(args)
	if err := cfg.ValidateServe(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	store, err := filestore.Open(cfg.DataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer store.Close()

	svc := cms.New(store, cfg.DefaultLocale, cfg.MaxUploadBytes)
	svc.MaxImagePixels = cfg.MaxImagePixels
	mcpSrv := mcp.New(svc, Version)
	srv := &httpapi.Server{
		CMS:         svc,
		APIKey:      cfg.APIKey,
		DeliveryKey: cfg.DeliveryKey,
		PreviewKey:  cfg.PreviewToken(),
		Cache:       &imagepipe.Cache{Dir: filepath.Join(cfg.DataDir, "cache", "images")},
		MCP:         mcpSrv,
	}
	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("kludd %s listening on http://%s (data %s)", Version, cfg.Addr, cfg.DataDir)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	_ = httpSrv.Close()
	return 0
}

func runMCP(args []string) int {
	cfg := config.FromEnv()
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	config.BindMCPFlags(fs, &cfg)
	_ = fs.Parse(args)
	store, err := filestore.Open(cfg.DataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer store.Close()
	svc := cms.New(store, cfg.DefaultLocale, cfg.MaxUploadBytes)
	svc.MaxImagePixels = cfg.MaxImagePixels
	srv := mcp.New(svc, Version)
	if err := srv.ServeStdio(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

# kludd-cms

kludd-cms is a headless content management system written in Go. It stores content types, entries, and assets, and serves them over a management API, a read-only delivery API, an image pipeline, and a Model Context Protocol (MCP) server.

The project is inspired by Contentful's content model and JSON shapes. It is an independent implementation.

## Design goals

- **Standard library only.** `go.mod` has no third-party modules. The image pipeline and MCP server are implemented with the Go standard library.
- **Single static binary.** Build with `CGO_ENABLED=0`. Static files such as the landing page are embedded.
- **Small runtime.** The default store keeps an in-memory index and writes JSON snapshots plus an append-only journal.
- **Contributor-friendly layout.** Packages under `internal/` have narrow responsibilities so later work (webhooks, locales, roles, search) can land without rewriting the core.

## Quickstart

Requirements: Go 1.22 or later.

```bash
git clone <repository-url>
cd kludd-cms
make build
export KLUDD_API_KEY=dev-secret
./bin/kludd serve --data-dir ./data --addr 127.0.0.1:8080
```

Install from the module path:

```bash
go install github.com/baktakt/kludd-cms/cmd/kludd@latest
```

`make build` prints the resulting binary size. The process listens on `127.0.0.1:8080` by default.

### Create a content type

```bash
curl -sS -X POST http://127.0.0.1:8080/api/management/content_types \
  -H "Authorization: Bearer $KLUDD_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "sys": {"id": "article"},
    "name": "Article",
    "displayField": "title",
    "fields": [
      {"id": "title", "name": "Title", "type": "Symbol", "required": true},
      {"id": "body", "name": "Body", "type": "Text", "localized": true}
    ]
  }'
```

### Create and publish an entry

```bash
curl -sS -X POST "http://127.0.0.1:8080/api/management/entries?content_type=article" \
  -H "Authorization: Bearer $KLUDD_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "sys": {"id": "hello"},
    "fields": {
      "title": {"en-US": "Hello"},
      "body": {"en-US": "First published entry."}
    }
  }'

curl -sS -X PUT http://127.0.0.1:8080/api/management/entries/hello/published \
  -H "Authorization: Bearer $KLUDD_API_KEY"
```

### Fetch via the delivery API

The delivery API returns only published content. Field values are flattened to a single locale.

```bash
curl -sS "http://127.0.0.1:8080/api/delivery/entries?content_type=article&fields.title=Hello&include=1"
curl -sS "http://127.0.0.1:8080/api/delivery/entries/hello"
```

If `KLUDD_DELIVERY_KEY` is set, pass it as a Bearer token or `access_token` query parameter.

### Upload and transform an image

```bash
curl -sS -X POST http://127.0.0.1:8080/api/management/assets \
  -H "Authorization: Bearer $KLUDD_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"sys": {"id": "hero"}, "fields": {"title": "Hero"}}'

curl -sS -X POST "http://127.0.0.1:8080/api/management/assets/hero/file?fileName=hero.png" \
  -H "Authorization: Bearer $KLUDD_API_KEY" \
  -H "Content-Type: image/png" \
  --data-binary @hero.png

curl -sS -X PUT http://127.0.0.1:8080/api/management/assets/hero/published \
  -H "Authorization: Bearer $KLUDD_API_KEY"

curl -sS -o hero-small.jpg "http://127.0.0.1:8080/images/hero?w=320&h=180&fit=cover&fm=jpeg&q=80"
```

`GET /images/{id}` and `GET /assets/{id}/file` follow the delivery rules: they serve only published assets, and they require the delivery token when `KLUDD_DELIVERY_KEY` is set (`Authorization: Bearer` or `access_token`). Draft files are available only on the preview routes `GET /api/preview/images/{id}` and `GET /api/preview/assets/{id}/file`, which require the preview key.

Supported query parameters: `w`/`width`, `h`/`height`, `fit` (`contain`, `cover`, `fill`), `fm`/`format` (`jpeg`, `png`), `q`/`quality`. Transformed variants are cached under the data directory. Source images larger than `KLUDD_MAX_IMAGE_PIXELS` (default 40 megapixels) are rejected on upload and transform.

The Go standard library has no WebP or AVIF encoder. This release encodes JPEG and PNG only.

### Connect an MCP client

Stdio (for clients that launch a subprocess):

```json
{
  "mcpServers": {
    "kludd-cms": {
      "command": "/absolute/path/to/kludd",
      "args": ["mcp", "--data-dir", "/absolute/path/to/data"]
    }
  }
}
```

Streamable HTTP (while `kludd serve` is running):

```json
{
  "mcpServers": {
    "kludd-cms": {
      "url": "http://127.0.0.1:8080/mcp",
      "headers": {
        "Authorization": "Bearer dev-secret"
      }
    }
  }
}
```

The same shape works for Claude Desktop, Claude Code, and other MCP clients. Tools include `list_content_types`, `create_content_type`, `list_entries`, `get_entry`, `create_entry`, `update_entry`, `publish_entry`, and `upload_asset`.

## CLI

```
kludd serve     Start the HTTP server
kludd mcp       Run the MCP server on stdio
kludd version   Print the version
```

Configuration comes from flags and `KLUDD_*` environment variables. Flags override the environment. See `kludd help`.

| Setting | Flag | Environment |
| --- | --- | --- |
| Data directory | `--data-dir` | `KLUDD_DATA_DIR` |
| Listen address | `--addr` | `KLUDD_ADDR` |
| Management key | `--api-key` | `KLUDD_API_KEY` |
| Delivery key | `--delivery-key` | `KLUDD_DELIVERY_KEY` |
| Preview key | `--preview-key` | `KLUDD_PREVIEW_KEY` |
| Default locale | `--locale` | `KLUDD_DEFAULT_LOCALE` |
| Max image pixels | `--max-image-pixels` | `KLUDD_MAX_IMAGE_PIXELS` |

The management API always requires the management key. The delivery API is public unless a delivery key is configured. Preview uses the preview key, or the management key when no preview key is set. Published image and file URLs use the same delivery token rules.

## JavaScript client

A zero-runtime-dependency TypeScript client for the Delivery API lives in [`clients/js`](clients/js/). It wraps entry, asset, and content type reads, resolves `includes` links, and can fetch transformed images with an Authorization header for `<img>` use.

```bash
make client
```

See [clients/js/README.md](clients/js/README.md) for a copy-paste browser example.

## Architecture

```
cmd/kludd              CLI entrypoint
internal/config        Flags and environment
internal/model         Content types, entries, assets, validation
internal/storage       Persistence interface
internal/storage/filestore
                       Default JSON + journal store
internal/cms           Application service (versioning, publish, query)
internal/httpapi       Management, delivery, preview, images, MCP HTTP
internal/imagepipe     Decode, bilinear resize, JPEG/PNG encode, disk cache
internal/mcp           JSON-RPC 2.0 MCP server (stdio and Streamable HTTP)
internal/web           Embedded landing page
clients/js             TypeScript Delivery API client
```

HTTP handlers and MCP tools both call `internal/cms`. Storage is behind `storage.Store`, so another backend can replace the file store later.

More detail: [ARCHITECTURE.md](ARCHITECTURE.md) and [docs/](docs/).

## Tests

```bash
go test ./...
go vet ./...
make smoke
make client-test
```

## Roadmap

Good first issues and next steps:

- Multiple locales and locale fallback configuration
- Richer delivery filters (`[in]`, `[match]`, ranges) and cursor pagination
- Webhooks on publish and unpublish
- Role-based management tokens
- Full-text search over published entries
- Content type migrations and field deletion rules
- Asset processing for non-image files (metadata only is already stored)
- Optional TLS and reverse-proxy headers
- Journal replay and compaction for the file store
- A small management UI (out of scope for this skeleton)

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md), [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md), and [SECURITY.md](SECURITY.md).

## License

Apache License 2.0. See [LICENSE](LICENSE).

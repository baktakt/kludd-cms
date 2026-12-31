# Architecture

kludd-cms is a single process. `kludd serve` loads the store, builds the CMS service, and exposes HTTP. `kludd mcp` loads the same store and speaks MCP on stdio.

## Request path

```
client
  -> httpapi (auth, JSON, routing)
    -> cms.Service (validation, versions, publish)
      -> storage.Store
        -> filestore (default)
```

MCP tool calls skip HTTP routing and enter `cms.Service` directly. That keeps publish rules identical for REST and agents.

## Packages

| Package | Responsibility | Depends on |
| --- | --- | --- |
| `internal/model` | Types and validation. No I/O. | standard library |
| `internal/storage` | `Store` interface and not-found errors. | `model` |
| `internal/storage/filestore` | Default store. | `storage`, `model` |
| `internal/cms` | Use cases: CRUD, publish, query, link resolution. | `storage`, `model` |
| `internal/imagepipe` | Image transforms and variant cache. | standard library |
| `internal/httpapi` | REST, auth, image serving, MCP HTTP mount. | `cms`, `imagepipe`, `mcp` |
| `internal/mcp` | JSON-RPC, tools, stdio, Streamable HTTP. | `cms` |
| `internal/config` | Flags and environment. | standard library |
| `internal/web` | Embedded landing page. | standard library |
| `cmd/kludd` | Process wiring. | the packages above |

New features should follow the same split. For example, webhooks belong in a new package called from `cms` after a successful publish, not from individual HTTP handlers.

## Content model

A content type has an id, name, optional display field, and a list of fields. Field types: Symbol, Text, Integer, Number, Boolean, Date, Location, Object, Link, Array. Fields may be required, localized, and carry basic validations (`size`, `range`, `in`, `regexp`, `linkContentType`).

Every write increments `sys.version`. Publish copies the current draft into a published snapshot and records `publishedVersion`. Delivery reads only published snapshots. Preview reads drafts.

Management field values are locale maps (`{"en-US": "Hello"}`). Flat values are accepted and stored under the default locale. Delivery flattens to one locale.

## Storage

The default store writes one JSON file per resource:

```
<data>/
  content_types/<id>.json
  entries/<id>.json
  assets/<id>.json
  files/<id>
  journal.log
  cache/images/<hash>
```

Writes use temp file, `fsync`, and rename so a crash cannot leave a truncated snapshot. After a successful snapshot the store appends a line to `journal.log`. On startup, snapshots are loaded into maps. Reads never scan the journal.

This layout is inspectable with ordinary tools, needs no CGO, and stays small. It is aimed at a single node. A future store can implement `storage.Store` for other backends.

The journal is an audit trail and a hook for later compaction or replay. Snapshots are the source of truth today.

## APIs

Management (`/api/management/...`) requires the management API key. It can create, update, delete, publish, and unpublish content types, entries, and assets.

Delivery (`/api/delivery/...`) is read-only and returns published resources. Query parameters: `content_type`, field equality (`fields.title=Hello` or `title=Hello`), `limit`, `skip`, `order`, `locale`, `include`.

Preview (`/api/preview/...`) returns drafts and requires the preview key.

Published images are served at `/images/{id}` with optional transforms. Published original files are at `/assets/{id}/file`. Those routes follow delivery auth and hide drafts. Preview image and file routes live under `/api/preview/` and require the preview key. Publishing snapshots the asset binary so a later draft upload cannot change delivery bytes.

JSON responses use Contentful-style `sys`, `fields`, and collection wrappers (`sys.type = Array`, `total`, `skip`, `limit`, `items`, optional `includes`).

## Auth

Tokens are compared in constant time. Clients send `Authorization: Bearer <token>` or `access_token`. There are no user accounts in this release.

## MCP

The server implements JSON-RPC 2.0 and the MCP lifecycle: `initialize`, `notifications/initialized`, `ping`, `tools/list`, `tools/call`.

Stdio messages are one JSON object per line. Stdout carries only MCP messages.

Streamable HTTP is mounted at `/mcp`. POST accepts a single JSON-RPC message and returns `application/json` for requests or `202` for notifications. The server issues `Mcp-Session-Id` on initialize. GET returns 405 because this server does not offer a standalone SSE stream. Origin headers other than localhost or the request host are rejected.

## Images

Uploads inspect dimensions with `image.DecodeConfig` and reject sources above `KLUDD_MAX_IMAGE_PIXELS` before a full decode. The same check runs before transforms. Resize uses bilinear sampling implemented in `imagepipe`. Output is JPEG or PNG. The standard library cannot encode WebP or AVIF.

A TypeScript Delivery API client lives in `clients/js`. It is not part of the Go binary.

## What this release does not include

Webhooks, roles, multi-space tenancy, a visual editor, and a search index are intentionally absent. The package layout leaves room for them.

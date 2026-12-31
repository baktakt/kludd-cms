# HTTP API

Base URL for local serve: `http://127.0.0.1:8080`.

Send the management key as `Authorization: Bearer <key>` or `?access_token=<key>`.

Optimistic concurrency: send `X-Kludd-Version` with the current `sys.version` on updates. A mismatch returns 409.

## Management

| Method | Path | Action |
| --- | --- | --- |
| GET, POST | `/api/management/content_types` | List or create |
| GET, PUT, DELETE | `/api/management/content_types/{id}` | Read, upsert, delete |
| PUT | `/api/management/content_types/{id}/published` | Publish content type |
| GET, POST | `/api/management/entries` | List or create (`content_type` query or `sys.contentType`) |
| GET, PUT, DELETE | `/api/management/entries/{id}` | Read, upsert, delete |
| PUT, DELETE | `/api/management/entries/{id}/published` | Publish or unpublish |
| GET, POST | `/api/management/assets` | List or create metadata |
| GET, PUT, DELETE | `/api/management/assets/{id}` | Read, upsert, delete |
| POST, PUT | `/api/management/assets/{id}/file` | Upload raw body or multipart `file` |
| PUT, DELETE | `/api/management/assets/{id}/published` | Publish or unpublish |

## Delivery

| Method | Path | Action |
| --- | --- | --- |
| GET | `/api/delivery/content_types` | List content types |
| GET | `/api/delivery/entries` | List published entries |
| GET | `/api/delivery/entries/{id}` | Get one published entry |
| GET | `/api/delivery/assets` | List published assets |
| GET | `/api/delivery/assets/{id}` | Get one published asset |

Query: `content_type`, `limit`, `skip`, `order` (`sys.createdAt`, `-sys.updatedAt`, `fields.title`), `locale`, `include` (link depth, default 1), and field equality.

## Preview

Same paths under `/api/preview/`, returning drafts. Requires the preview key.

## Files and images

| Method | Path | Action |
| --- | --- | --- |
| GET | `/assets/{id}/file` | Published original file |
| GET | `/images/{id}` | Published image, optional transform |
| GET | `/api/preview/assets/{id}/file` | Draft original file (preview key) |
| GET | `/api/preview/images/{id}` | Draft image, optional transform (preview key) |

Published file and image routes use the delivery token when one is configured.

## Errors

```json
{
  "sys": {"type": "Error", "id": "NotFound"},
  "message": "entry \"missing\" not found"
}
```

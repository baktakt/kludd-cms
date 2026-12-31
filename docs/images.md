# Image pipeline

`GET /images/{id}` serves a published asset. Query parameters trigger an on-the-fly transform.

Access rules match the Delivery API:

- Only published asset versions are served.
- When `KLUDD_DELIVERY_KEY` is set, send `Authorization: Bearer <token>` or `access_token`.
- Draft files are available only with the preview key at `GET /api/preview/images/{id}` and `GET /api/preview/assets/{id}/file`.

Publishing copies the current binary to a published snapshot. A later draft upload does not change delivery bytes until the asset is published again.

Cache headers:

- Public published responses (no delivery key): `Cache-Control: public, max-age=86400`
- Token-protected delivery responses: `Cache-Control: private, no-store`
- Preview responses: `Cache-Control: private, no-store`

The transform cache key includes asset id, version, visibility mode (`published` or `preview`), and transform options.

| Parameter | Meaning |
| --- | --- |
| `w`, `width` | Target width in pixels |
| `h`, `height` | Target height in pixels |
| `fit` | `contain` (default), `cover`, or `fill` |
| `fm`, `format` | `jpeg` or `png` |
| `q`, `quality` | JPEG quality, 1-100 (default 85) |

Implementation notes:

- Decode: JPEG, PNG, GIF (`image/jpeg`, `image/png`, `image/gif`)
- Resize: bilinear sampling in `internal/imagepipe`
- Encode: JPEG and PNG
- Pixel limit: `image.DecodeConfig` runs before a full decode. Images above `KLUDD_MAX_IMAGE_PIXELS` (default 40,000,000) are rejected on upload and transform.
- Cache: `<data>/cache/images/` keyed by asset id, version, visibility mode, and transform options

The Go standard library has no WebP or AVIF encoder. Requests for those formats return an error. Adding them would require a third-party module or a large amount of new codec code, both of which are out of scope for the zero-dependency rule.

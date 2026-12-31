# Image pipeline

`GET /images/{id}` serves an asset file. Query parameters trigger an on-the-fly transform:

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
- Cache: `<data>/cache/images/` keyed by asset id, version, and transform options

The Go standard library has no WebP or AVIF encoder. Requests for those formats return an error. Adding them would require a third-party module or a large amount of new codec code, both of which are out of scope for the zero-dependency rule.

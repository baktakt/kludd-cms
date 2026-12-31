# @kludd-cms/client

Zero-dependency TypeScript client for the kludd-cms Delivery API. It uses `fetch`, ships ESM and type declarations, and runs in browsers and Node 18+.

## Install and build

From this directory:

```bash
npm install
npm run build
npm test
```

From the repository root:

```bash
make client
```

## Plain web page

Serve the built files next to your page, or import from a bundler. This example assumes the CMS is on the same origin or allows CORS, and that published images are public.

```html
<!DOCTYPE html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <title>Articles</title>
  </head>
  <body>
    <ul id="list"></ul>
    <script type="module">
      import { createClient, resolveEntryLinks } from "./dist/index.js";

      const client = createClient({
        baseUrl: "http://127.0.0.1:8080",
        deliveryToken: "", // set this when KLUDD_DELIVERY_KEY is configured
      });

      const page = await client.getEntries({
        content_type: "article",
        include: 1,
        order: "-sys.updatedAt",
      });

      const list = document.getElementById("list");
      for (const entry of page.items) {
        const fields = resolveEntryLinks(entry, page.includes);
        const item = document.createElement("li");
        item.textContent = fields.title ?? entry.sys.id;

        if (fields.hero?.fields?.file) {
          const img = document.createElement("img");
          // Prefer fetchImage when the delivery API requires a token:
          // <img src> cannot send an Authorization header.
          const handle = await client.fetchImageObjectUrl(fields.hero.sys.id, {
            w: 320,
            h: 180,
            fit: "cover",
            fm: "jpeg",
            q: 80,
          });
          img.src = handle.url;
          img.onload = () => handle.revoke();
          item.appendChild(img);
        }
        list.appendChild(item);
      }
    </script>
  </body>
</html>
```

## API

```ts
const client = createClient({
  baseUrl: "http://127.0.0.1:8080",
  deliveryToken: "optional-delivery-key",
  previewToken: "optional-preview-key",
  preview: false,
});

await client.getEntries({ content_type: "article", filters: { title: "Hello" }, limit: 10, skip: 0, order: "sys.createdAt", include: 1, locale: "en-US" });
await client.getEntry("hello", { include: 1 });
await client.getAssets({ limit: 20 });
await client.getAsset("hero");
await client.getContentTypes();
await client.getContentType("article");
```

Every JSON call sends `Authorization: Bearer <token>` when a token is configured.

Set `preview: true` to read drafts from `/api/preview/...` and preview image routes. Preview mode requires `previewToken`.

## Images

Browsers cannot attach an `Authorization` header to `<img src>`.

- `fetchImage(assetId, options)` fetches with the header and returns a `Blob`.
- `fetchImageObjectUrl(assetId, options)` returns `{ url, blob, revoke }`. Call `revoke()` when finished.
- `imageUrl(assetId, options)` builds a transform URL for public-read setups.

Transform options: `w`/`width`, `h`/`height`, `fit` (`contain`, `cover`, `fill`), `fm`/`format` (`jpeg`, `png`), `q`/`quality`.

`imageUrl(..., { includeAccessToken: true })` appends `access_token`. **Do not put tokens in URLs unless you accept the risk.** Query tokens leak through access logs, `Referer` headers, and browser history. Use `fetchImage` for token-protected APIs.

## Link helpers

Delivery responses keep links as `{ sys: { type: "Link", linkType, id } }` and put resolved resources in `includes`.

```ts
import { resolveLink, resolveEntryLinks } from "@kludd-cms/client";

const author = resolveLink(entry.fields.author, page.includes);
const fields = resolveEntryLinks(entry, page.includes);
```

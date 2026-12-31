import assert from "node:assert/strict";
import { describe, it } from "node:test";
import {
  createClient,
  isLink,
  resolveEntryLinks,
  resolveLink,
} from "../dist/index.js";

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("KluddClient", () => {
  it("sends the delivery token and query parameters", async () => {
    const calls = [];
    const client = createClient({
      baseUrl: "http://cms.example",
      deliveryToken: "deliv",
      fetch: async (url, init) => {
        calls.push({ url: String(url), headers: init.headers });
        return jsonResponse({
          sys: { type: "Array", id: "" },
          total: 1,
          skip: 0,
          limit: 10,
          items: [{ sys: { type: "Entry", id: "hello" }, fields: { title: "Hello" } }],
        });
      },
    });

    const result = await client.getEntries({
      content_type: "article",
      limit: 10,
      skip: 0,
      order: "-sys.updatedAt",
      include: 2,
      locale: "en-US",
      filters: { "fields.title": "Hello" },
    });

    assert.equal(result.total, 1);
    assert.equal(calls.length, 1);
    assert.match(calls[0].url, /\/api\/delivery\/entries\?/);
    assert.match(calls[0].url, /content_type=article/);
    assert.match(calls[0].url, /fields.title=Hello/);
    assert.equal(calls[0].headers.Authorization, "Bearer deliv");
  });

  it("uses preview routes and the preview token", async () => {
    const calls = [];
    const client = createClient({
      baseUrl: "http://cms.example/",
      preview: true,
      previewToken: "prev",
      fetch: async (url, init) => {
        calls.push({ url: String(url), headers: init.headers });
        return jsonResponse({ sys: { type: "Entry", id: "draft" }, fields: { title: "Draft" } });
      },
    });

    await client.getEntry("draft");
    assert.equal(calls[0].url, "http://cms.example/api/preview/entries/draft");
    assert.equal(calls[0].headers.Authorization, "Bearer prev");
    assert.equal(
      client.imageUrl("hero", { w: 320, h: 180, fit: "cover", fm: "jpeg", q: 80 }),
      "http://cms.example/api/preview/images/hero?w=320&h=180&fit=cover&fm=jpeg&q=80",
    );
  });

  it("builds image URLs and can attach access_token", () => {
    const client = createClient({
      baseUrl: "http://cms.example",
      deliveryToken: "deliv",
    });
    assert.equal(
      client.imageUrl("hero", { width: 100, format: "png" }),
      "http://cms.example/images/hero?w=100&fm=png",
    );
    assert.equal(
      client.imageUrl("hero", { w: 100, includeAccessToken: true }),
      "http://cms.example/images/hero?w=100&access_token=deliv",
    );
  });

  it("fetchImage sends the Authorization header", async () => {
    const calls = [];
    const client = createClient({
      baseUrl: "http://cms.example",
      deliveryToken: "deliv",
      fetch: async (url, init) => {
        calls.push({ url: String(url), headers: init.headers });
        return new Response(new Uint8Array([1, 2, 3]), {
          status: 200,
          headers: { "Content-Type": "image/jpeg" },
        });
      },
    });
    const blob = await client.fetchImage("hero", { w: 8, fm: "jpeg" });
    assert.equal(blob.size, 3);
    assert.equal(calls[0].url, "http://cms.example/images/hero?w=8&fm=jpeg");
    assert.equal(calls[0].headers.Authorization, "Bearer deliv");
  });
});

describe("link helpers", () => {
  it("resolves entry and asset links from includes", () => {
    const includes = {
      Entry: [{ sys: { type: "Entry", id: "author1" }, fields: { name: "Ada" } }],
      Asset: [{ sys: { type: "Asset", id: "hero" }, fields: { title: "Hero" } }],
    };
    const entry = {
      sys: { type: "Entry", id: "post" },
      fields: {
        title: "Hello",
        author: { sys: { type: "Link", linkType: "Entry", id: "author1" } },
        gallery: [{ sys: { type: "Link", linkType: "Asset", id: "hero" } }],
      },
    };
    assert.equal(isLink(entry.fields.author), true);
    assert.equal(resolveLink(entry.fields.author, includes).fields.name, "Ada");
    const resolved = resolveEntryLinks(entry, includes);
    assert.equal(resolved.author.fields.name, "Ada");
    assert.equal(resolved.gallery[0].fields.title, "Hero");
  });
});

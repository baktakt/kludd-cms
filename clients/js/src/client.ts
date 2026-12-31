import type {
  Asset,
  AssetQuery,
  ClientOptions,
  Collection,
  ContentType,
  Entry,
  EntryQuery,
  ImageTransformOptions,
  ObjectUrlHandle,
} from "./types.js";
import { KluddError } from "./types.js";

export class KluddClient {
  readonly baseUrl: string;
  readonly deliveryToken?: string;
  readonly previewToken?: string;
  readonly preview: boolean;
  private readonly fetchImpl: typeof fetch;

  constructor(options: ClientOptions) {
    if (!options.baseUrl) {
      throw new Error("baseUrl is required");
    }
    this.baseUrl = options.baseUrl.replace(/\/+$/, "");
    this.deliveryToken = options.deliveryToken;
    this.previewToken = options.previewToken;
    this.preview = !!options.preview;
    this.fetchImpl = options.fetch ?? fetch;
    if (this.preview && !this.previewToken) {
      throw new Error("previewToken is required when preview is true");
    }
  }

  getEntries<TFields = Record<string, unknown>>(
    query: EntryQuery = {},
  ): Promise<Collection<Entry<TFields>>> {
    return this.getJSON(this.apiPrefix() + "/entries", this.entryParams(query));
  }

  getEntry<TFields = Record<string, unknown>>(
    id: string,
    query: Pick<EntryQuery, "include" | "locale"> = {},
  ): Promise<Entry<TFields>> {
    return this.getJSON(
      this.apiPrefix() + "/entries/" + encodeURIComponent(id),
      this.pick(query, ["include", "locale"]),
    );
  }

  getAssets(query: AssetQuery = {}): Promise<Collection<Asset>> {
    return this.getJSON(this.apiPrefix() + "/assets", this.pick(query, ["limit", "skip", "locale"]));
  }

  getAsset(id: string, query: Pick<AssetQuery, "locale"> = {}): Promise<Asset> {
    return this.getJSON(
      this.apiPrefix() + "/assets/" + encodeURIComponent(id),
      this.pick(query, ["locale"]),
    );
  }

  getContentTypes(): Promise<Collection<ContentType>> {
    return this.getJSON("/api/delivery/content_types", {});
  }

  getContentType(id: string): Promise<ContentType> {
    return this.getJSON("/api/delivery/content_types/" + encodeURIComponent(id), {});
  }

  /**
   * Fetch an image with the Authorization header and return a Blob.
   * Use this when the delivery API requires a token: `<img src>` cannot
   * attach headers.
   */
  async fetchImage(assetId: string, options: ImageTransformOptions = {}): Promise<Blob> {
    const url = this.imageUrl(assetId, { ...options, includeAccessToken: false });
    const response = await this.fetchImpl(url, { headers: this.authHeaders() });
    if (!response.ok) {
      throw await this.toError(response);
    }
    return response.blob();
  }

  /**
   * Fetch an image and return a blob: object URL plus a revoke helper.
   * Call `revoke()` when the image is no longer needed.
   */
  async fetchImageObjectUrl(
    assetId: string,
    options: ImageTransformOptions = {},
  ): Promise<ObjectUrlHandle> {
    const blob = await this.fetchImage(assetId, options);
    const url = URL.createObjectURL(blob);
    return {
      url,
      blob,
      revoke: () => URL.revokeObjectURL(url),
    };
  }

  /**
   * Build an image transform URL.
   *
   * If `includeAccessToken` is true, the delivery token is added as a query
   * parameter. That is convenient for `<img src>` on public-read setups, but
   * tokens in URLs leak through logs, Referer headers, and history. Prefer
   * `fetchImage` for token-protected APIs.
   */
  imageUrl(assetId: string, options: ImageTransformOptions = {}): string {
    const path = this.preview
      ? "/api/preview/images/" + encodeURIComponent(assetId)
      : "/images/" + encodeURIComponent(assetId);
    const params = new URLSearchParams();
    const width = options.w ?? options.width;
    const height = options.h ?? options.height;
    const format = options.fm ?? options.format;
    const quality = options.q ?? options.quality;
    if (width != null) params.set("w", String(width));
    if (height != null) params.set("h", String(height));
    if (options.fit) params.set("fit", options.fit);
    if (format) params.set("fm", format);
    if (quality != null) params.set("q", String(quality));
    if (options.includeAccessToken) {
      const token = this.preview ? this.previewToken : this.deliveryToken;
      if (token) params.set("access_token", token);
    }
    const qs = params.toString();
    return this.baseUrl + path + (qs ? "?" + qs : "");
  }

  fileUrl(assetId: string, includeAccessToken = false): string {
    const path = this.preview
      ? "/api/preview/assets/" + encodeURIComponent(assetId) + "/file"
      : "/assets/" + encodeURIComponent(assetId) + "/file";
    if (!includeAccessToken) {
      return this.baseUrl + path;
    }
    const token = this.preview ? this.previewToken : this.deliveryToken;
    if (!token) {
      return this.baseUrl + path;
    }
    return this.baseUrl + path + "?access_token=" + encodeURIComponent(token);
  }

  private apiPrefix(): string {
    return this.preview ? "/api/preview" : "/api/delivery";
  }

  private token(): string | undefined {
    return this.preview ? this.previewToken : this.deliveryToken;
  }

  private authHeaders(): Record<string, string> {
    const token = this.token();
    if (!token) {
      return {};
    }
    return { Authorization: "Bearer " + token };
  }

  private entryParams(query: EntryQuery): Record<string, string> {
    const params = this.pick(query, ["content_type", "limit", "skip", "order", "include", "locale"]);
    if (query.filters) {
      for (const [key, value] of Object.entries(query.filters)) {
        params[key] = String(value);
      }
    }
    return params;
  }

  private pick(query: object, keys: string[]): Record<string, string> {
    const params: Record<string, string> = {};
    const record = query as Record<string, unknown>;
    for (const key of keys) {
      const value = record[key];
      if (value !== undefined && value !== null && value !== "") {
        params[key] = String(value);
      }
    }
    return params;
  }

  private async getJSON<T>(path: string, params: Record<string, string>): Promise<T> {
    const search = new URLSearchParams(params);
    const qs = search.toString();
    const url = this.baseUrl + path + (qs ? "?" + qs : "");
    const response = await this.fetchImpl(url, { headers: this.authHeaders() });
    if (!response.ok) {
      throw await this.toError(response);
    }
    return (await response.json()) as T;
  }

  private async toError(response: Response): Promise<KluddError> {
    let body: unknown = undefined;
    try {
      body = await response.json();
    } catch {
      body = await response.text().catch(() => undefined);
    }
    const message =
      body && typeof body === "object" && "message" in body
        ? String((body as { message: unknown }).message)
        : "request failed with status " + response.status;
    return new KluddError(message, response.status, body);
  }
}

export function createClient(options: ClientOptions): KluddClient {
  return new KluddClient(options);
}

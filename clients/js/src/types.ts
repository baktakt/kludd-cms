export interface SysLink {
  type: string;
  linkType: string;
  id: string;
}

export interface Link {
  sys: SysLink;
}

export interface Sys {
  type: string;
  id: string;
  version?: number;
  createdAt?: string;
  updatedAt?: string;
  publishedVersion?: number;
  publishedAt?: string;
  firstPublishedAt?: string;
  locale?: string;
  contentType?: Link;
  space?: Link;
  environment?: Link;
}

export interface Entry<TFields = Record<string, unknown>> {
  sys: Sys;
  fields: TFields;
  includes?: Includes;
}

export interface AssetFile {
  url: string;
  fileName: string;
  contentType: string;
  details: {
    size: number;
    image?: { width: number; height: number };
  };
}

export interface AssetFields {
  title?: string;
  description?: string;
  file?: AssetFile;
}

export interface Asset {
  sys: Sys;
  fields: AssetFields;
}

export interface ContentTypeField {
  id: string;
  name: string;
  type: string;
  linkType?: string;
  required?: boolean;
  localized?: boolean;
}

export interface ContentType {
  sys: Sys;
  name: string;
  description?: string;
  displayField?: string;
  fields: ContentTypeField[];
}

export interface Includes {
  Entry?: Entry[];
  Asset?: Asset[];
}

export interface Collection<T> {
  sys: Sys;
  total: number;
  skip: number;
  limit: number;
  items: T[];
  includes?: Includes;
}

export interface EntryQuery {
  content_type?: string;
  limit?: number;
  skip?: number;
  order?: string;
  include?: number;
  locale?: string;
  /** Field equality filters. Keys may be `title` or `fields.title`. */
  filters?: Record<string, string | number | boolean>;
}

export interface AssetQuery {
  limit?: number;
  skip?: number;
  locale?: string;
}

export type ImageFit = "contain" | "cover" | "fill";
export type ImageFormat = "jpeg" | "jpg" | "png";

export interface ImageTransformOptions {
  w?: number;
  h?: number;
  width?: number;
  height?: number;
  fit?: ImageFit;
  fm?: ImageFormat;
  format?: ImageFormat;
  q?: number;
  quality?: number;
  /**
   * When true, append the delivery token as `access_token`.
   * Tokens in URLs can leak via logs, Referer headers, and browser history.
   * Prefer `fetchImage` when the delivery API requires a token.
   */
  includeAccessToken?: boolean;
}

export interface ClientOptions {
  baseUrl: string;
  /** Delivery token. Sent on every delivery call when set. */
  deliveryToken?: string;
  /** Preview token. Required when `preview` is true. */
  previewToken?: string;
  /** When true, read drafts from the preview API and preview image routes. */
  preview?: boolean;
  fetch?: typeof fetch;
}

export interface ObjectUrlHandle {
  url: string;
  blob: Blob;
  revoke: () => void;
}

export class KluddError extends Error {
  status: number;
  body: unknown;

  constructor(message: string, status: number, body: unknown) {
    super(message);
    this.name = "KluddError";
    this.status = status;
    this.body = body;
  }
}

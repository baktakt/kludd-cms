import type { Asset, Entry, Includes, Link } from "./types.js";

export function isLink(value: unknown): value is Link {
  if (!value || typeof value !== "object") {
    return false;
  }
  const sys = (value as Link).sys;
  return !!sys && sys.type === "Link" && typeof sys.id === "string";
}

export function resolveLink(
  link: Link,
  includes: Includes | undefined,
): Entry | Asset | undefined {
  if (!includes) {
    return undefined;
  }
  if (link.sys.linkType === "Asset") {
    return includes.Asset?.find((item) => item.sys.id === link.sys.id);
  }
  if (link.sys.linkType === "Entry") {
    return includes.Entry?.find((item) => item.sys.id === link.sys.id);
  }
  return undefined;
}

export function resolveEntryLinks(
  entry: Entry,
  includes: Includes | undefined,
): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(entry.fields ?? {})) {
    out[key] = resolveValue(value, includes);
  }
  return out;
}

function resolveValue(value: unknown, includes: Includes | undefined): unknown {
  if (isLink(value)) {
    return resolveLink(value, includes) ?? value;
  }
  if (Array.isArray(value)) {
    return value.map((item) => resolveValue(item, includes));
  }
  return value;
}

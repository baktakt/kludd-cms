# Package guide for contributors

Read this before adding a package.

## Rules

1. `cmd/kludd` wires the process. It should not contain business rules.
2. `internal/model` stays free of I/O.
3. `internal/cms` is the only place that decides whether a write is valid.
4. `internal/httpapi` and `internal/mcp` translate protocols. They call `cms.Service`.
5. New persistence backends implement `storage.Store`.
6. Do not import `internal/httpapi` from `internal/cms` or `internal/mcp`.

## Suggested homes for future work

| Feature | Where it should start |
| --- | --- |
| Webhooks | New `internal/webhook`, invoked from `cms` after publish |
| Locales | `internal/model` plus locale config in `internal/config` |
| Roles | Auth checks in `internal/httpapi` and `internal/mcp`, policy in a new package |
| Search | New `internal/search`, updated from `cms` on publish |
| Alternate store | New package under `internal/storage/` |
| Delivery client | `clients/js` (TypeScript, no runtime dependencies) |

## Tests

Put tests next to the package they cover. End-to-end HTTP coverage lives in `internal/httpapi`. The smoke script in `scripts/smoke.sh` exercises the built binary.

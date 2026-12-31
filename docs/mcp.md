# MCP server

kludd-cms implements the Model Context Protocol with JSON-RPC 2.0.

## Transports

- Stdio: `kludd mcp --data-dir ./data`
- Streamable HTTP: `POST /mcp` on `kludd serve`

HTTP calls require the management API key.

## Lifecycle

1. Client sends `initialize` with `protocolVersion`, `capabilities`, and `clientInfo`.
2. Server replies with a negotiated version, `tools` capability, and `serverInfo.name = kludd-cms`.
3. Client sends `notifications/initialized`.
4. Client calls `tools/list` and `tools/call`.

Supported protocol versions: `2025-11-25`, `2025-06-18`, `2025-03-26`, `2024-11-05`.

## Tools

| Tool | Purpose |
| --- | --- |
| `list_content_types` | List content types |
| `create_content_type` | Create a content type |
| `list_entries` | List draft entries |
| `get_entry` | Get one draft entry |
| `create_entry` | Create a draft entry |
| `update_entry` | Replace draft fields |
| `publish_entry` | Publish an entry |
| `upload_asset` | Create an asset from base64 data |

Tool failures that the model should see are returned as `isError: true` inside the tool result. Unknown tools and malformed calls use JSON-RPC errors.

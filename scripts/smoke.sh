#!/usr/bin/env bash
# End-to-end smoke test against a freshly built kludd binary.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="${ROOT}/bin/kludd"
DATA="$(mktemp -d)"
ADDR="127.0.0.1:18080"
KEY="smoke-secret"
BASE="http://${ADDR}"

cleanup() {
  if [[ -n "${PID:-}" ]] && kill -0 "$PID" 2>/dev/null; then
    kill "$PID" 2>/dev/null || true
    wait "$PID" 2>/dev/null || true
  fi
  rm -rf "$DATA"
}
trap cleanup EXIT

if [[ ! -x "$BIN" ]]; then
  echo "missing $BIN; run make build first" >&2
  exit 1
fi

KLUDD_DATA_DIR="$DATA" KLUDD_ADDR="$ADDR" KLUDD_API_KEY="$KEY" "$BIN" serve >/tmp/kludd-smoke.log 2>&1 &
PID=$!

for i in $(seq 1 50); do
  if curl -sf "$BASE/healthz" >/dev/null; then
    break
  fi
  sleep 0.1
done
curl -sf "$BASE/healthz" >/dev/null

auth=(-H "Authorization: Bearer ${KEY}" -H "Content-Type: application/json")

curl -sf "${auth[@]}" -X POST "$BASE/api/management/content_types" -d '{
  "sys": {"id": "article"},
  "name": "Article",
  "displayField": "title",
  "fields": [
    {"id": "title", "name": "Title", "type": "Symbol", "required": true}
  ]
}' >/dev/null

curl -sf "${auth[@]}" -X POST "$BASE/api/management/entries?content_type=article" -d '{
  "sys": {"id": "hello"},
  "fields": {"title": {"en-US": "Hello"}}
}' >/dev/null

curl -sf "${auth[@]}" -X PUT "$BASE/api/management/entries/hello/published" >/dev/null

DELIVERY="$(curl -sf "$BASE/api/delivery/entries/hello")"
echo "$DELIVERY" | grep -q '"Hello"'

# 1x1 RGB PNG that the Go standard library decoder accepts
PNG_B64="iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR42mP4z8AAAAMBAQD3A0FDAAAAAElFTkSuQmCC"
echo "$PNG_B64" | base64 -d > "$DATA/pixel.png"

curl -sf "${auth[@]}" -X POST "$BASE/api/management/assets" -d '{
  "sys": {"id": "pixel"},
  "fields": {"title": "Pixel"}
}' >/dev/null

curl -sf -H "Authorization: Bearer ${KEY}" -H "Content-Type: image/png" \
  --data-binary @"$DATA/pixel.png" \
  "$BASE/api/management/assets/pixel/file?fileName=pixel.png" >/dev/null

curl -sf "${auth[@]}" -X PUT "$BASE/api/management/assets/pixel/published" >/dev/null

curl -sf -D "$DATA/img.hdr" -o "$DATA/img.jpg" "$BASE/images/pixel?w=1&h=1&fm=jpeg&q=80"
grep -qi "image/jpeg" "$DATA/img.hdr"
test -s "$DATA/img.jpg"

MCP_INIT='{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}'
MCP_LIST='{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
MCP_CALL='{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_content_types","arguments":{}}}'

curl -sf -H "Authorization: Bearer ${KEY}" -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d "$MCP_INIT" "$BASE/mcp" | grep -q kludd-cms

curl -sf -H "Authorization: Bearer ${KEY}" -H "Content-Type: application/json" \
  -d "$MCP_LIST" "$BASE/mcp" | grep -q list_content_types

curl -sf -H "Authorization: Bearer ${KEY}" -H "Content-Type: application/json" \
  -d "$MCP_CALL" "$BASE/mcp" | grep -q article

# stdio MCP
printf '%s\n%s\n%s\n' "$MCP_INIT" '{"jsonrpc":"2.0","method":"notifications/initialized"}' "$MCP_LIST" \
  | KLUDD_DATA_DIR="$DATA" "$BIN" mcp | grep -q list_entries

echo "smoke test passed"

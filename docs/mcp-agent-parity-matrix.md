# MCP → Agent Client/Daemon Parity Matrix (2026-03-03)

This document defines migration decisions for moving `roderik mcp` to a thin wrapper over the new `agent-client` / `agent-daemon` architecture.

## Decision Summary

- `duck` and `yttrans` are required in the new world and are browser-independent; **client-only** execution is acceptable.
- Network tooling (`network_list`, `network_save`, `network_set_logging`) is required and must migrate to first-class new-architecture commands.
- DOM navigation helpers are explicitly **not required** in the new world and should not block MCP thin-wrapper cutover.
- MCP `shutdown` must stop only daemon sessions started by that MCP process.
- MCP wrapper should support both desktop and headless browser backends in one server process via dual daemon sessions.
- Daemon lifecycle is lazy: start backend sessions on first request, including requests arriving later at runtime.
- Browser-coupled tools should use deterministic default backend routing with optional explicit backend override; client-only tools must ignore/reject backend routing.

## Cutover-Critical Set (must land before `roderik-p21`)

| MCP tool/capability | Migrated target | Execution mode | Status | Owner ticket |
|---|---|---|---|---|
| `duck` | `agent-client duck` (+ MCP adapter) | client-only | planned | `roderik-8ol` |
| `yttrans` | `agent-client yttrans` (+ MCP adapter) | client-only | planned | `roderik-f42` |
| `network_list` | `agent-client network-list` / daemon action | daemon | planned | `roderik-rp9` |
| `network_save` | `agent-client network-save` / daemon action | daemon | planned | `roderik-rp9` |
| `network_set_logging` | `agent-client network-set-logging` / daemon action | daemon | planned | `roderik-rp9` |
| MCP `shutdown` behavior | MCP adapter -> daemon shutdown | daemon lifecycle | planned | `roderik-p21` |

## Full Tool Matrix

Legend:
- **covered**: can already be mapped to current client/daemon actions.
- **migrate-now**: required for cutover; owner ticket exists.
- **do-not-migrate**: explicitly not required in the new architecture.
- **defer**: not cutover-critical; revisit after thin-wrapper baseline.

| MCP tool | Current new-world mapping | Execution mode | Decision | Owner ticket |
|---|---|---|---|---|
| `load_url` | `agent-client open` | daemon | covered | `roderik-p21` |
| `get_html` | `agent-client content` | daemon | covered | `roderik-p21` |
| `text` | `agent-client get text` (+ adapter formatting) | daemon | covered | `roderik-p21` |
| `run_js` | `agent-client evaluate` | daemon | covered | `roderik-p21` |
| `duck` | new `agent-client duck` | client-only | migrate-now | `roderik-8ol` |
| `yttrans` | new `agent-client yttrans` | client-only | migrate-now | `roderik-f42` |
| `network_list` | new `agent-client network-list` | daemon | migrate-now | `roderik-rp9` |
| `network_save` | new `agent-client network-save` | daemon | migrate-now | `roderik-rp9` |
| `network_set_logging` | new `agent-client network-set-logging` | daemon | migrate-now | `roderik-rp9` |
| `shutdown` | MCP adapter shutdowns daemon + wrapper session | daemon lifecycle | migrate-now | `roderik-p21` |
| `to_markdown` | no direct action yet | daemon | defer | `roderik-p21` |
| `capture_screenshot` | no direct action yet | daemon | defer | `roderik-p21` |
| `capture_pdf` | no direct action yet | daemon | defer | `roderik-p21` |
| `box` | no direct action yet | daemon | defer | `roderik-p21` |
| `computedstyles` | no direct action yet | daemon | defer | `roderik-p21` |
| `describe` | no direct action yet | daemon | defer | `roderik-p21` |
| `xpath` | no direct action yet | daemon | defer | `roderik-p21` |
| `search` | n/a | n/a | do-not-migrate | `roderik-9c0` |
| `head` | n/a | n/a | do-not-migrate | `roderik-9c0` |
| `next` | n/a | n/a | do-not-migrate | `roderik-9c0` |
| `prev` | n/a | n/a | do-not-migrate | `roderik-9c0` |
| `elem` | n/a | n/a | do-not-migrate | `roderik-9c0` |
| `child` | n/a | n/a | do-not-migrate | `roderik-9c0` |
| `parent` | n/a | n/a | do-not-migrate | `roderik-9c0` |
| `html` | n/a | n/a | do-not-migrate | `roderik-9c0` |
| `click` | n/a (DOM-nav family excluded for MCP cutover scope) | n/a | do-not-migrate | `roderik-9c0` |
| `type` | n/a (DOM-nav family excluded for MCP cutover scope) | n/a | do-not-migrate | `roderik-9c0` |

## Notes

- `yttrans` exists in MCP today, but is not currently represented in `internal/ai/tools/registry.go`; migration work should normalize registry + MCP exposure via the new adapter path.
- `roderik-p21` currently depends on all cutover-critical tickets: `roderik-8ol`, `roderik-f42`, `roderik-rp9`, `roderik-9c0`.
- Session naming/routing convention for `roderik-p21`: canonical managed sessions should be stable (for example `mcp-headless` and `mcp-desktop`) so backend overrides resolve predictably.

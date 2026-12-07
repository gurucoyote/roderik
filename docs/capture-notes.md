# Capture & Print Feature Notes

_Last updated: October 10, 2025_

This document tracks the ongoing work to let Roderik grab screenshots and PDF prints from the active Chrome session. The implementation is a shared Rod helper layer (`browser/capture.go`) behind the daemon and the MCP command bus.

---

## Goals

- One capture pipeline usable from the daemon and the MCP server.
- Sensible defaults (local `captures/` folder, PNG screenshots, letter-sized PDFs).
- Configurable but concise flag surfaces—avoid option sprawl while surfacing the key knobs people expect (selector clips, full-page, paper size, margins, etc.).
- Allow MCP clients to decide whether they want inline base64 blobs or on-disk artifacts.

## Current Implementation

### Shared Helpers (`browser/capture.go`)

- `CaptureScreenshot(page, opts)` wraps `Page.Screenshot`, `ScrollScreenshot`, and `Element.Screenshot`.
  - Supports selector, full-page, scroll, custom clip, PNG/JPEG with optional quality.
- `CapturePDF(page, opts)` wraps `Page.PDF` and streams bytes back with paper size, scale, margin configuration.
- Returns a `Result` `{Data []byte, MimeType string}` so callers can choose to save or embed.

### Capture entry points

Screenshots, PDF prints and markdown captures are daemon actions. The former
`roderik screenshot` and `roderik pdf` CLI subcommands were removed with the
2026-12 slimming; the daemon actions are reached through MCP `agent_run`:

```
{"command":"capture_screenshot","args":{"full_page":true}}
{"command":"capture_pdf","args":{"size":"A4","margin":0.5}}
{"command":"capture_markdown","args":{}}
```

The args mirror the former CLI flags:

- `url`: optional navigation before the capture
- `selector`, `full_page`, `scroll`: capture region
- `format`: `png` (default) or `jpeg`; `quality`: JPEG quality
- `output`, `dir`, `name`: where the file is written
- `return`: `file` or `binary`, depending on whether the MCP client wants a path or the bytes
- PDF only: `size`, `margin`, `scale`

Both commands will load the provided URL (if any) before capture; otherwise they operate on the currently loaded page. Output is printed as an absolute path plus size summary.

#### Tests

- The former `cmd/capture_test.go` was removed together with the CLI subcommands; capture behaviour is covered through the daemon and MCP tests.

### MCP commands (`agent_run`)

The commands `capture_screenshot`, `capture_pdf` and `capture_markdown` are dispatched to the daemon:

- Accept `url` to trigger navigation inside the tool.
- Reuse the shared helper structs.
- Parameters largely match the CLI flags but in snake_case (e.g., `full_page`, `quality`, `size`).
- `return` argument chooses `binary` (inline base64) vs. `file` (write locally + embedded resource reference). Large captures auto-switch to `file`.
- `output` lets the caller dictate the file path when `return="file"`.

Each command returns a companion text message describing where the artifact lives and the output size. When stored to disk the server includes a `resource` content item pointing at the local file URI with a base64 copy for clients that want a direct download.

#### Tests

## Open Items / Next Steps

- **User prompts for directories**: arguments only, there is no interactive prompt any more.
- **Element clipping options**: we support selector capture; explicit viewport clips may need a flag if requested.
- **Compression controls**: consider surfacing width/height resizing for screenshots to keep payloads small.
- **Testing**: add fixture-driven tests once module downloads are available inside CI (current sandbox blocks `proxy.golang.org`).

Please extend this file as the capture pipeline evolves. Keep argument names in sync between the MCP schema and this document.

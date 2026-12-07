# Technical Debt & Follow-Ups

This document tracks outstanding cleanups and improvement ideas that surfaced while hardening the MCP and CLI experience. When you address an item, update this list or delete the entry entirely so we keep the debt register current.

## Replace Remaining Rod `Must*` Calls

The original `TodoMustElimination.txt` enumerated lingering `Must*` helpers that will panic on error. Each needs a defensive wrapper so the CLI/MCP server returns an actionable error instead of crashing.

- [x] `cmd/css.go`: `CurrentElement.MustEval(...)` inside `computedstyles`
- [x] `cmd/a11y.go`:
  - `Page.MustElement("body")` in `quax` URL loading path
  - `Page.MustElement("html")` in the Markdown exporter path
- [x] `cmd/inspect.go`: `Page.MustElement("html")` when the `html` command loads a URL
- [x] `cmd/mcp.go` tool handlers:
  - `load_url`: `page.MustElement("body")`, `page.MustInfo().URL`
  - `to_markdown`: `page.MustElement("body")`
- [x] `cmd/navigate.go`: `CurrentElement.MustElement(":first-child")` in `child`
- [x] `cmd/root.go`:
  - `stealth.MustPage(Browser)`
  - `Browser.MustPage("about:blank")`
  - `Page.MustWaitLoad().MustWaitIdle()`
  - `Page.MustInfo().URL`
  - `ReportElement`: `el.MustEval(...)`, `el.MustElements("*")`, `el.MustText()`

When removing a `Must*`, propagate the resulting error back through the command/tool so the user sees which operation failed and why.

## MCP Navigation Backlog

Captured originally in `mcp-navigation.txt` (2025‑10‑07).

- [x] Guard against duplicate `Page.EachEvent` listeners when a page is loaded repeatedly from MCP clients.
- [x] Expose the old CLI DOM navigation helpers (`search`, `head`, `next`, `prev`, `elem`, ...) as MCP tools: the helpers and the REPL that hosted them were removed with the 2026-12 slimming; the daemon exposes `snapshot`, `click`, `find-best` and `act` instead.
- [x] `RODERIK_ENABLE_LOAD_URL`: the environment gate is gone together with the legacy MCP tool surface. `load_url` is a normal `agent_run` command again.

## Code Review Follow-Ups

Highlights from the Gemini review (2025‑10‑07):

- [ ] Finish the `Must*` de-risking noted above (already itemised).
- [ ] Add unit and integration tests (`go test ./...`) so future MCP changes are covered by automation.
- [ ] Introduce structured logging (e.g. `zap`, `zerolog`, or a structured `log/slog` setup) to simplify triage when the MCP server is embedded in other agents.

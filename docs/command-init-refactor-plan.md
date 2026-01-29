# Command Init + Registry Refactor Plan

## Context
Roderik currently uses Cobra for both real CLI subcommands and the interactive REPL commands. The REPL loop in `main.go` calls `RootCmd.Execute()` on every input line, which re-runs `RootCmd.PersistentPreRun` each time. MCP is a Cobra subcommand (`roderik mcp`), so `PersistentPreRun` runs at server start.

This creates confusing and sometimes wasteful behavior:
- MCP start (non-desktop) eagerly starts a headless browser due to `PersistentPreRun`, even though tools are otherwise lazy.
- REPL re-triggers global init repeatedly; transient failures can reset state or cause re-init loops.

The goal is to centralize stateful init and make it explicitly callable from the REPL dispatcher and MCP tool handlers, while still supporting CLI entrypoints.

## Current State (summary)

### Init / stateful functions
- `cmd/root.go`:
  - `RootCmd.PersistentPreRun` performs logging + browser/profile init depending on flags.
  - `ensurePageReady()` lazily attaches/launches Browser+Page if nil.
  - global state: `Browser`, `Page`, `CurrentElement`, `browserInitErr`, `Desktop`, `Interactive`, etc.
- `cmd/state.go`:
  - `withPage(...)` serializes access and calls `ensurePageReady()`.

### Entry points
- CLI: `RootCmd.Execute()` (always hits `PersistentPreRun`).
- REPL: `main.go` loop invokes `RootCmd.Execute()` per line; thus `PersistentPreRun` runs per line.
- MCP: `mcp` subcommand; start hits `PersistentPreRun`, tools then call `withPage(...)`.

### Existing test that asserts lazy desktop init
- `cmd/mcp_lazy_test.go` verifies desktop MCP does NOT attach on startup; it only attaches on first `withPage(...)` access.

## Proposed Refactor (minimal behavior change)

### 1) Extract mode-aware init helpers
Introduce small functions (names TBD) that isolate what is currently inside `PersistentPreRun`:

- `InitLogging()`
  - Wraps `ensureLoggingSetup()`.

- `InitDesktopProfile(mode)`
  - For desktop mode, picks between `ensureDesktopProfileSelection` vs `ensureDesktopProfileSelectionNonInteractive`.
  - `mode` is a small enum or bools (CLI/REPL/MCP).

- `EnsureBrowser(mode)`
  - For CLI: eager init for one-shot commands (existing behavior).
  - For MCP server start: **no browser init** (defer to tool call).
  - For REPL: no eager init, defer to interactive commands.

- `EnsurePageReady()` (existing)
  - Stays the single lazy entry for any action needing Browser/Page.

### 2) Update call sites

- Cobra `PersistentPreRun`:
  - Always: `InitLogging()`
  - If `cmd.Name() == "mcp"`:
    - If desktop: run `InitDesktopProfile(mode=MCP)`
    - Skip browser/page init
  - Else (normal CLI): run `EnsureBrowser(mode=CLI)`

- REPL dispatcher:
  - Call `InitLogging()` once before entering the loop.
  - For each REPL command that needs browser state, call `EnsurePageReady()` (or wrap in `withPage(...)`).

- MCP tool handlers:
  - Continue to wrap with `withPage(...)` for all page-using tools.
  - Avoid any browser init during server start.

### 3) Tests to add
- `TestMCPNonDesktopLazyInitSkipsStartup` (mirrors existing desktop test).
  - Verify `prepareBrowserFunc` not called during `PersistentPreRun` for `mcp` in non-desktop mode.
- (Optional) REPL test (if we add REPL dispatcher function):
  - Verify REPL loop does not eager-init browser until first command requires it.

## Alignment with Vannevar-style command registry
Once init is separated from Cobra, a lightweight REPL command registry can be introduced without changing CLI:
- Keep Cobra for true CLI commands + flags.
- Add a separate registry for interactive-only commands.
- REPL dispatcher maps input to that registry, calling `EnsurePageReady()` only when needed.

This mirrors `vannevar`’s `commands.Registry` (flat map + completions) without sacrificing Cobra features for CLI.

## Risks / Notes
- Avoid double-init: both `PersistentPreRun` and `withPage(...)` must not both eagerly launch on MCP start.
- Preserve desktop profile selection behavior: MCP must remain non-interactive.
- Ensure `browserInitErr` is only set by CLI paths, not REPL/MCP tool calls.

## Next Steps
1) Implement helper functions + wire call sites.
2) Add non-desktop MCP lazy-init test.
3) Optional: add REPL dispatcher wrapper to avoid `RootCmd.Execute()` per line.

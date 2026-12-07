# Agent Daemon + Client Spec

## Status Note

This document describes the dedicated CLI client/daemon architecture. The interactive REPL it replaced was removed in December 2026. Current MCP behavior is related but separate:
- `roderik mcp-headless` and `roderik.exe mcp-desktop` are dedicated single-backend MCP servers.
- The compatibility `roderik mcp` command starts the headless server.
- In production, MCP browser commands still route through the client/daemon transport rather than bypassing it entirely.

## Summary
Introduce `roderik agent-daemon` and `roderik agent-client` as new subcommands. The daemon is a long-running local service that owns Rod browser sessions, snapshots, and refs. The client is a stateless CLI that speaks a lightweight JSON-line protocol over a local socket to the daemon, similar to agent-browser's daemon model. This is a clean, fresh implementation that shares internal helpers where appropriate while not reusing existing Cobra/REPL commands.

## Goals
- Provide an agent-browser-like CLI experience without Playwright/Node.
- Make snapshot+refs the primary interaction model.
- Keep existing `roderik` CLI/MCP behavior unchanged.
- Use a minimal, low-latency local protocol (NDJSON) between client and daemon.

## Non-Goals (Phase 1)
- Expose the full agent-browser command set.
- Replace the existing REPL, MCP server, or CLI flow.
- Support remote or network-exposed daemon endpoints.

## Fresh Start Boundaries
- `agent-daemon` and `agent-client` must not import `cmd/` (Cobra/REPL handlers).
- Shared logic should live in `internal/agent/*` packages; existing helpers may be lifted into these packages as needed.

## UX Overview

### Daemon
```
roderik agent-daemon [flags]
```
- Starts and owns local browser sessions.
- Listens on a local socket/port.
- Manages ref caches and session state.
- `--desktop` attaches to a Windows desktop Chrome instance instead of launching headless.
- `--profile` selects the Windows Chrome profile directory (defaults to `Roderik-<session>`; `Roderik` for the default session).
- `--profile-title` overrides the friendly profile title (best effort).
- When `--desktop` is set, the daemon first tries to attach to an already-running Chrome DevTools endpoint for the selected profile (via `DevToolsActivePort`); if none is found it launches Chrome with a dynamic remote-debugging port (`--remote-debugging-port=0`) and then re-attaches via that profile's `DevToolsActivePort`.
- If no profile is set, compatibility probing of existing fixed-port endpoints may still be used as fallback.
- On WSL, desktop-mode `agent-daemon`/`agent-client` commands are delegated to Windows `roderik.exe` (when available) so desktop automation runs natively on Windows instead of relying on WSL->Windows DevTools loopback reachability.
- Set `RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1` to force local (Linux-side) desktop attach attempts from WSL for debugging only.
- Set `RODERIK_WINDOWS_EXE=/path/to/roderik.exe` to pin the delegated Windows binary.
- Delegated runs emit a stderr diagnostic in the form `[desktop] WSL delegation enabled; running Windows binary: ...` so the execution path is explicit in logs.
- For delegated `agent-client --desktop` commands, a preflight ping compares delegated Windows build/protocol against the local Linux CLI build/protocol and fails early with remediation text when incompatible.

### Client
```
roderik agent-client <command> [args...]
```
- Stateless CLI that sends a single command and prints a response.
- `--json` prints raw response data.
- `--session` selects the session name.
- Auto-starts the daemon if it is not already running, launching it detached so it survives the client exit.
- `--desktop`, `--profile`, and `--profile-title` are forwarded when auto-starting the daemon; if `--profile` is omitted, the daemon derives it from the session name.
- For desktop mode, idempotent read actions (`ping`, `snapshot`, `get`, `content`) use bounded auto-retry in the client on transient transport failures and transient daemon timeout/target-closed errors.

## Transport & Protocol

### Transport
- Unix/macOS/Linux: Unix domain socket per session at `~/.roderik/agent/<session>.sock`.
- Windows: deterministic localhost TCP port per session (hashed from session name), with `~/.roderik/agent/<session>.port` as the discovery file and `~/.roderik/agent/<session>.pid` for process liveness.

### Session Naming
- Sessions must match `^[a-zA-Z0-9_-]+$`.

### Message Framing
- NDJSON (one JSON object per line).

### Request
```
{ "version": 1, "id": "r123", "action": "snapshot", "params": { "interactive": true } }
```

### Response
```
{ "version": 1, "id": "r123", "success": true, "data": { "snapshot": "...", "refs": { ... } } }
```
Responses include ref freshness metadata:
- `refs_valid` (bool): whether refs are currently valid.
- `refs_generation` (int): increments on each snapshot.
`ping` responses also include:
- `protocol_version` (int)
- `build_version` (string)

### Error
```
{ "version": 1, "id": "r123", "success": false, "error": "message" }
```

## Phase 1 Command Set

### Navigation
- `open <url>`

### Snapshot + Refs
- `snapshot [-i] [-C] [-c] [-d <n>] [-s <selector>]`

### Interaction (selector or @ref)
- `click <sel|@ref>`
- `fill <sel|@ref> <text>`
- `type <sel|@ref> <text>`
- `press <key>` (keyboard press on the active element)
- `bring-to-front` (focus the active page)

### Wait
- `wait <selector|ms>`
- `wait --url <pattern>`
- `wait --text <text>`
- `wait --load <load|domcontentloaded|networkidle>`
- `wait --fn <js>`

### Getters
- `get text [sel|@ref]`
- `get url`
- `get title`

### Content + JS
- `content [selector]` (alias: `get_html`)
- `evaluate <script>` (alias: `run_js`)

### Capture
Future work.

### State
Future work.

### Session
- `ping`
- `close`
- `cleanup` (close session-owned page targets, close browser, and report verification state)

## Snapshot + Refs Design

### Inputs
- Uses the Accessibility Tree via `proto.AccessibilityQueryAXTree`.
- Optional `-C` cursor-interactive sweep (onclick, cursor:pointer, tabindex) via DOM JS probe.

### Outputs
- A compact, indented tree with refs (`@e1`) that target elements.
- A ref map stored server-side per session.

### Ref Lifecycle
- Refs are invalidated on navigation (`open`, `PageFrameNavigated`).
- DOM mutation invalidation is deferred (explicitly out of scope for Phase 1).
- Snapshot regenerates the ref map and resets numbering.
- Note: if refs are used after DOM changes without navigation, behavior may be stale; future work should invalidate on click/type or DOM mutation events.
- When refs are invalid, responses include `refs_valid=false` and the client warns to re-run `snapshot`.

### Ref Resolution
- Prefer `BackendNodeID` -> `proto.DOMResolveNode` -> `page.ElementFromObject`.
- Fallback to selector when needed (cursor-interactive elements).

## Daemon Responsibilities
- Manage sessions (browser context, page list, ref cache).
- Auto-launch browser on first command when needed.
- Maintain ref cache and invalidate on navigation.
- Provide state save/load across sessions.
- Handle shutdown and cleanup of sockets.

## Client Responsibilities
- Parse CLI args to protocol requests.
- Handle `--json` output.
- Surface human-readable errors by default.
- Warn if daemon/client versions differ (protocol or build).

## Package Structure

New internal packages:
- `internal/agent/protocol` (request/response types, parsing)
- `internal/agent/daemon` (server, session manager)
- `internal/agent/client` (connection, send/receive)
- `internal/agent/snapshot` (AX snapshot + refs)

New cobra commands:
- `cmd/agent_daemon.go`
- `cmd/agent_client.go`

Reuse:
- `internal/appdirs` for path resolution.
- `browser/` for screenshot/pdf.

## Testing (TDD)
- Protocol parsing tests (valid/invalid JSON, required fields).
- Snapshot tests against static HTML fixtures.
- Ref resolution tests with navigation invalidation.
- Daemon/client integration tests using temp sockets and fake sessions.
- Command parsing tests for `agent-client` CLI.

## Open Decisions
- Depth of Phase 1 command parity with agent-browser.

## MCP Migration Reference
- See `docs/mcp-agent-parity-matrix.md` for the current MCP->new-architecture parity decisions, cutover-critical subset, and owner tickets.
- MCP servers are dedicated single-backend processes (`mcp-headless` on Linux and `mcp-desktop` on Windows) layered on top of the client/daemon transport.

## Future Command Ideas
- `select <sel|@ref> <value...>`
- `check <sel|@ref>`
- `uncheck <sel|@ref>`
- `scroll <dir> [px]`
- `screenshot [path] [--full] [--annotate]`
- `pdf [path]`
- `state save <path>`
- `state load <path>`
- `state list`
- `state clear [name]`

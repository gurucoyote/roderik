---
name: roderik-agent-client
description: Roderik's agent-client + agent-daemon CLI workflow. Use for browser automation and client-only features (duck/yttrans). MCP is optional.
allowed-tools: Bash(./roderik agent-client:*), Bash(./roderik agent-daemon:*)
---

# Browser Automation with `roderik agent-client`

## Core Workflow

1. **Start daemon** (or let the client autostart it): `./roderik agent-daemon`
   - Windows desktop attach: `./roderik agent-daemon --desktop --profile <dir> --profile-title "Friendly Title"` (defaults to `Roderik-<session>`; `Roderik` for the default session)
   - From WSL with `--desktop`, commands delegate to Windows `roderik.exe` by default and print `[desktop] WSL delegation enabled; running Windows binary: ...`.
   - Use `RODERIK_WINDOWS_EXE=/path/to/roderik.exe` to pin the Windows binary, or `RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1` to force local attach for diagnostics.
   - Delegated `agent-client --desktop` runs perform a compatibility preflight (`ping`) and fail fast if delegated Windows build/protocol does not match the local Linux CLI.
   - To share an existing Windows Chrome window, start Chrome with the same profile directory and remote debugging enabled (recommended: `--remote-debugging-port=0`, fixed ports also work) so the daemon can read that profile's `DevToolsActivePort` and attach without spawning a new window.
2. **Open URL**: `./roderik agent-client open <url>`
3. **Snapshot for refs**: `./roderik agent-client snapshot -i`
   - If you see `[agent] refs are invalid`, re-run `snapshot` before using `@e*` refs.
4. **Interact using refs or selectors**: `click`, `fill`, `type`, `press`
5. **Wait/re-snapshot after navigation or DOM changes**
   - `./roderik agent-client wait --refs-valid`
   - `./roderik agent-client wait --refs-invalid`

## MCP Is Optional

- Preferred default is direct `agent-client`/`agent-daemon`.
- Use MCP only when an external MCP host/client requires it.
- MCP runs the same command model (`agent_help` + `agent_run`) and can route browser commands to `headless`/`desktop` backends.

Example:
```bash
./roderik agent-client open https://example.com
./roderik agent-client snapshot -i
./roderik agent-client fill @e1 "user@example.com"
./roderik agent-client press Enter
./roderik agent-client wait --load load
./roderik agent-client snapshot -i
```

## Essential Commands

```bash
# Navigation
./roderik agent-client open <url>
./roderik agent-client close

# Desktop attach (Windows Chrome)
./roderik agent-client --desktop --profile <dir> --profile-title "Friendly Title" open https://example.com
./roderik agent-daemon --desktop --profile <dir> --profile-title "Friendly Title"

# Snapshot + refs
./roderik agent-client snapshot -i
./roderik agent-client snapshot -i -C        # include cursor-interactive elements
./roderik agent-client snapshot -c            # clickable-only
./roderik agent-client snapshot -s "#selector" # scoped snapshot
./roderik agent-client snapshot -d 2          # depth limit

# Interaction (selector or @ref)
./roderik agent-client click <sel|@ref>
./roderik agent-client fill <sel|@ref> "text"
./roderik agent-client type <sel|@ref> "text"
./roderik agent-client press Enter
./roderik agent-client bring-to-front

# Wait
./roderik agent-client wait <selector|ms>
./roderik agent-client wait --url "<pattern>"
./roderik agent-client wait --text "<text>"
./roderik agent-client wait --load load
./roderik agent-client wait --fn "<js>"
./roderik agent-client wait --refs-valid
./roderik agent-client wait --refs-invalid

# Get info
./roderik agent-client get url
./roderik agent-client get title

# Content + JS (agent-browser compatible)
./roderik agent-client content [selector]
./roderik agent-client evaluate "<js>"
./roderik agent-client get_html [selector]   # alias for content
./roderik agent-client run_js "<js>"         # alias for evaluate

# Capture/convert (CLI commands)
./roderik to_markdown [url]
./roderik screenshot [url]
./roderik pdf [url]

# Network
./roderik agent-client network-list
./roderik agent-client network-save --request-id <id>
./roderik agent-client network-set-logging --enabled true

# Client-only (no browser/daemon needed)
./roderik agent-client duck "<query>" [--num N]
./roderik agent-client yttrans <youtube-url> [--language en]

# Health check
./roderik agent-client ping
./roderik agent-client cleanup
```

If daemon/client versions differ, the client warns on stderr (or includes a `warning` object in `--json` output).

## Practical Tips (Reduce Snapshot Noise)

- **Scope snapshots** with `-s` to a results container instead of `body`.
- **Prefer clickable-only** with `-c` when hunting for links.
- **Use `-C`** to pick up cursor:pointer divs and JS-only buttons.
- **Limit depth** with `-d` for large pages.

## Common Patterns

### Search → Extract
```bash
./roderik agent-client open "https://html.duckduckgo.com/html/?q=martin+spernau+site%3A365tomorrows.com"
./roderik agent-client snapshot -s body
```

### Form Submission
```bash
./roderik agent-client open https://example.com/login
./roderik agent-client snapshot -i
./roderik agent-client fill @e1 "user@example.com"
./roderik agent-client fill @e2 "password"
./roderik agent-client press Enter
./roderik agent-client wait --url "/dashboard"
```

## Limitations (Current)

The daemon currently supports: `open`, `snapshot`, `click`, `fill`, `type`, `press`, `wait`, `get`, `content`, `evaluate`, `capture-markdown`, `capture-screenshot`, `capture-pdf`, `network-list`, `network-save`, `network-set-logging`, `ping`, `close`, `pages`, `use`, `sync`, `close-tab`, `close-empty`, `cleanup`, `bring-to-front`.

`agent-client` currently exposes the core interaction/network surface; capture commands are available through top-level CLI commands (`to_markdown`, `screenshot`, `pdf`) and MCP command-bus routing.

DOM-tree navigation helpers from the legacy shell (`search`, `head`, `next`, `prev`, etc.) are intentionally not part of the new ref-based agent workflow.

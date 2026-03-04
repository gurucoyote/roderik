# Roderik

Roderik is a browser automation CLI with two primary layers:

- `agent-daemon`: long-lived browser/session runtime
- `agent-client`: command runner that talks to the daemon (auto-starts it when needed)

The legacy interactive DOM-navigation shell still exists, but current development is centered on the agent client/daemon path.

## Quick Start

```bash
# 1) Open a page (daemon autostarts)
./roderik agent-client open https://example.com

# 2) Build refs for robust interaction
./roderik agent-client snapshot -i

# 3) Interact
./roderik agent-client click @e1
./roderik agent-client fill @e2 "hello"

# 4) Extract
./roderik agent-client content
./roderik agent-client evaluate "(() => document.title)()"
./roderik agent-client close
```

## Agent Client Commands (Current)

- Browser/session: `open`, `close`, `ping`, `pages`, `use`, `sync`, `close-tab`, `close-empty`, `cleanup`, `bring-to-front`
- Interaction: `snapshot`, `click`, `fill`, `type`, `press`, `wait`
- Read/extract: `get`, `content` (`get_html` alias), `evaluate` (`run_js` alias)
- Capture/network: `network-list`, `network-save`, `network-set-logging`
- Client-only (no browser session required): `duck`, `yttrans`

## Desktop + Headless

One runtime can operate both paths:

- Headless Linux backend
- Windows Chrome desktop backend (`--desktop`, with profile flags)

From WSL, desktop mode delegates to `roderik.exe` on Windows by default for reliability.

## Data Directories
- Persistent state now defaults to the system config directory (e.g. `$XDG_CONFIG_HOME/roderik` on Linux/macOS, `%AppData%\Roaming\roderik` on Windows) or `~/.roderik` when the config path is unavailable.
- Browser profiles live under `<base>/user_data`, temporary fallbacks are created inside the same directory, and network captures default to `<base>/user_data/downloads`.
- MCP logs are written to `<base>/logs/roderik-mcp.log` unless you override the path via `--log`.
- Override the defaults with `RODERIK_HOME` (sets the base), or the more specific `RODERIK_USER_DATA_DIR`, `RODERIK_LOG_DIR`, and `RODERIK_DOWNLOAD_DIR` environment variables when you need per-project storage.

## MCP Server (Thin Wrapper)

Run MCP via:

```bash
go run ./cmd/mcp.go
```

The MCP server is a thin command bus over the same agent workflow:

- `agent_help`: lists MCP-exposed command capabilities
- `agent_run`: executes a named command with args
- Browser-coupled commands route to daemon actions with optional `backend` override (`headless` or `desktop`)
- Client-only commands (`duck`, `yttrans`) run without daemon/browser routing
- Backend sessions are lazy-started on first use
- `shutdown` stops MCP and closes daemon sessions started by that MCP process

## Similar

This is a successor to my earlier attempt, called willbrowser, which was written in nodejs and the playwright framework. https://github.com/gurucoyote/willbrowser

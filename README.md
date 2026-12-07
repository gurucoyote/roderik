# Roderik

Roderik drives Chrome through the DevTools protocol. It runs as a long-lived
daemon plus a thin client, or as an MCP server that exposes the same workflow to
other agents. Two backends are supported:

- headless Chromium on Linux
- an already running Windows desktop Chrome, attached from WSL2

## Build

```bash
./cache-and-test.sh          # tests, Linux binary, Windows cross build
go build -o roderik .        # Linux binary only
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o roderik.exe .
```

The module and build caches live in `.cache/`, because network access in the
target environment is unreliable.

## Two ways to run

- `agent-daemon` keeps a browser session alive; `agent-client` sends one action
  per call and auto-starts the daemon when needed.
- `mcp-headless`, `mcp-desktop` and the compatibility alias `mcp` run an MCP
  server over stdio and expose `agent_help`, `agent_run` and `shutdown`.

## Quick start

```bash
./roderik agent-client open https://example.com   # daemon autostarts
./roderik agent-client snapshot -i                # build refs (@e1 ...)
./roderik agent-client click @e1
./roderik agent-client fill @e2 "hello"
./roderik agent-client content
./roderik agent-client close
```

## agent-client

Browser and session:
`open`, `pages`, `use`, `sync`, `snapshot`, `close`, `close-tab`, `close-empty`,
`cleanup`, `bring-to-front`, `ping`

Interaction:
`click`, `fill`, `type`, `press`, `wait`, `mouse-move`, `mouse-click`,
`scroll-into-view`, `settle`, `detect-changes`

Read and extract:
`get`, `content`, `evaluate`

Forms and intent:
`find-best`, `act`, `analyze-form`, `fill-form`, `fill-form-cdp`

Network:
`network-list`, `network-save`, `network-set-logging`, `allow-downloads`

Macro:
`macro --code "<javascript>"` runs ES5.1 code in a goja sandbox with the
browser commands available as globals.

Client-only, no browser session required:
`duck`, `yttrans`

Flags: `--session`, `--json`, `--debug`, `--desktop`, `--profile`,
`--profile-title`, `--daemon <path>`.

## agent-daemon

Starts or attaches to a session. Flags: `--session`, `--desktop`, `--profile`,
`--profile-title`, `--log-file`.

In WSL2, desktop mode delegates to `roderik.exe` on Windows by default; set
`RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1` to keep the attach inside Linux.

## MCP server

```bash
./roderik mcp-headless      # Linux, headless Chromium
./roderik.exe mcp-desktop   # Windows, interactive desktop Chrome
./roderik mcp               # compatibility alias for mcp-headless
```

The surface is a thin command bus:

- `agent_help` lists commands, their arguments and dispatch capabilities
- `agent_run` executes one named command with an optional args object
- `shutdown` stops the server and closes daemon sessions it started

Commands accepted by `agent_run`, in snake_case:

- navigation: `load_url`, `get_html`, `run_js`, `snapshot`, `snapshot_diff`
- capture: `capture_markdown`, `capture_screenshot`, `capture_pdf`
- interaction: `click`, `mouse_move`, `mouse_click`, `fill`, `type`, `press`,
  `wait`, `scroll_into_view`, `detect_changes`, `settle`
- forms: `analyze_form`, `fill_form`, `fill_form_cdp`
- intent: `find-best`, `act`
- session: `pages`, `use`, `sync`, `bring_to_front`, `close_tab`, `close_empty`,
  `cleanup`, `ping`, `close`
- network: `network_list`, `network_save`, `network_set_logging`
- macro: `macro`
- client-only: `duck`, `yttrans`

`--log <path>` overrides the MCP log location.

## Data directories

- Base directory: `$RODERIK_HOME`, else the system config dir plus `roderik`
  (`$XDG_CONFIG_HOME/roderik`, `%AppData%\roaming\roderik`), else `~/.roderik`.
- Browser profiles: `<base>/user_data`, temporary profiles are created inside
  the same directory and removed on exit.
- Downloads: `<base>/user_data/downloads` unless a path is passed to
  `allow-downloads`.
- Logs: `<base>/logs/roderik-mcp.log`.
- Overrides: `RODERIK_HOME`, `RODERIK_USER_DATA_DIR`, `RODERIK_LOG_DIR`,
  `RODERIK_DOWNLOAD_DIR`.

## More documentation

- `docs/mcp-troubleshooting.md` - operation and failure analysis
- `docs/mcp-playbooks.md` - Messenger DOM, voice capture, desktop upload
- `docs/messenger-conversation-export.md` - full conversation export with audio
- `docs/profile-management-plan.md` - profile handling
- `docs/wsl-windows-legacy.md` - older WSL setup notes
- `docs/goja-macro-engine-plan.md` and the other macro documents - macro engine

## Licence

Roderik is BSD 3-Clause, Copyright (c) 2026, Guru Coyote. See `LICENSE`.
Third-party code and the notices it requires are listed in `NOTICE`; the
Apache-2.0 parts (cobra, pprof) must travel with any redistributed binary.

## Similar

This is a successor to my earlier attempt, called willbrowser, which was written
in nodejs and the playwright framework. https://github.com/gurucoyote/willbrowser

---
name: roderik-browser-workflows
description: Generic Roderik browser automation skill for Codex CLI. Covers split MCP servers plus the agent-client/daemon CLI for Windows desktop Chrome and Linux headless Chromium.
allowed-tools: Bash(./roderik agent-client:*), Bash(./roderik agent-daemon:*), Bash(./roderik.exe agent-client:*), Bash(./roderik.exe agent-daemon:*), Bash(./scripts/win-roderik-client:*)
---

# Roderik Skill

Use this skill when:
- The user explicitly says `roderick` or `roderik`.
- The user asks for an interactive browser co-working session (human + agent in the same visible browser).
- The user asks for scripted browser automation (non-interactive/headless workflow).

## Browser Modes And Transports

There are two browser modes and two transport layers:
- Browser modes:
  - Windows desktop Chrome for shared interactive sessions.
  - Linux headless Chromium for fully automated runs.
- Transport layers:
  - Dedicated MCP servers: `mcp-headless` and `mcp-desktop`.
  - Direct CLI client/daemon workflow: `agent-client` + `agent-daemon`.

Use MCP when the host already exposes the `roderik` / `roderick-desktop` MCP tools.
Use `agent-client` directly when you are driving Roderik from a shell, harness, or script.

### 1) Windows Desktop Path (Interactive Co-Working)
Use when:
- A user must manually log in, solve MFA/captcha, or take over temporarily.
- The agent and user should share one visible Chrome session.

Core rules:
- Keep one stable session for the full task (for example `--session win`).
- Always run desktop commands with `--desktop`.
- After every navigation command, verify state with `get url` and `get title`.
- If refs are invalid, refresh with `snapshot`.
- If snapshot is sparse on dynamic pages, switch to `content`/`evaluate`.

### 2) Linux Headless Path (Automated Runs)
Use when:
- No human interaction is required.
- Deterministic scripted automation is preferred.
- CI/batch/non-visual execution is desired.

Core rules:
- Use non-desktop `agent-client` commands.
- Keep runs idempotent and verify page state after navigation.
- Prefer smaller evaluate payloads on complex pages.

## Trigger Guidance

- Primary trigger keyword: `roderick` (also `roderik`).
- Also apply this skill when users ask for:
  - interactive browser session
  - shared browser control
  - desktop browsing collaboration
  - automated headless browsing

## Canonical Command Patterns

```bash
# Core navigation
./roderik agent-client open <url>
./roderik agent-client get url
./roderik agent-client get title
./roderik agent-client close

# Snapshot + refs
./roderik agent-client snapshot -i
./roderik agent-client wait --refs-valid
./roderik agent-client wait --refs-invalid

# Interaction
./roderik agent-client click <sel|@ref>
./roderik agent-client fill <sel|@ref> "text"
./roderik agent-client type <sel|@ref> "text"
./roderik agent-client press Enter

# Content + JS
./roderik agent-client content [selector]
./roderik agent-client evaluate "<js>"
./roderik agent-client get_html [selector]   # alias for content
./roderik agent-client run_js "<js>"       # alias for evaluate

# Network
./roderik agent-client network-list
./roderik agent-client network-save --request-id <id>
./roderik agent-client network-set-logging --enabled true

# Health
./roderik agent-client ping
./roderik agent-client cleanup

# Desktop (shared interactive session)
./roderik agent-client --desktop --session <name> --profile <dir> open <url>
./roderik agent-client --desktop --session <name> --profile <dir> get url
./roderik agent-client --desktop --session <name> --profile <dir> get title

# Dedicated MCP servers
./roderik mcp-headless
./roderik.exe mcp-desktop

# WSL wrapper for native Windows execution
RODERIK_WIN_SYNC=1 ./scripts/win-roderik-client agent-client --desktop --session <name> --profile <dir> ping
./scripts/win-roderik-client agent-client --desktop --session <name> --profile <dir> open <url>
```

## Recovery Pattern (Desktop Transients)

- If you hit `context deadline exceeded`, `wsarecv`, or closed network errors:
  1) `./roderik agent-client --desktop --session <name> ping`
  2) retry the same command once
  3) if still failing, `./roderik agent-client --desktop --session <name> close`
  4) reopen target URL and continue
- Keep evaluate payloads small on heavy pages.
- Verify state with `get url` / `get title` after retries to avoid duplicate navigation.
- Navigation verify wrapper (mandatory after `open`, including timeout cases):
  1) run `open <url>`
  2) run `get url`
  3) run `get title`
  4) proceed only when URL/title match the intended target

## MCP Note

- MCP is split by backend:
  - `roderik mcp-headless` for Linux/headless
  - `roderik.exe mcp-desktop` for Windows desktop Chrome
- The compatibility `roderik mcp` command starts the headless server.
- Dedicated MCP servers are single-backend. Do not pass backend/session override args through `agent_run`; pick the correct server at startup.
- In production, MCP still talks to the client/daemon transport. If behavior differs from the CLI path, inspect the resident daemon and its log file, not just the MCP process.

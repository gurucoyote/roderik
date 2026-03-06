# MCP Troubleshooting Notes

This page collects recurring MCP issues for the current `roderik` MCP command-bus server (`agent_help` / `agent_run`) over the agent-client/daemon workflow.

## go-rod Helper Functions Missing

- **Symptom:** `TypeError: functions.selectable is not a function` (or any other `functions.<name>` is undefined) when running Rod-powered tools.
- **Why it happens:** Rod injects a JavaScript helper bundle into each browsing context. After navigation or frame swaps Chrome occasionally discards those helpers while Rod continues to call them.
- **Mitigations:**
  - Prefer Rod’s high-level selectors (`page.Elements("h1,h2")`, `el.Text()`, etc.) so Rod can re-inject helpers automatically.
  - Wrap custom JS calls in retry logic that refreshes the context when a helper is missing.
  - Re-initialise the helper bundle after navigation if you must keep using direct helper calls.

## Web Browser Tools Hang After Heavy Use

- **Observed:** October 7, 2025
- **Trigger:** Repeated markdown capture calls on large sites caused subsequent MCP calls to fail instantly with “tool call failed”.
- **What we saw:**
  - `roderik-mcp.log` stopped logging entirely after the last successful call.
  - Deleting the Chrome `user_data` profile did not help.
  - Even `shutdown` failed, which indicated that the bridge connection itself was dead.
- **Resolution:** Restarting the Codex CLI agent (the process hosting the MCP bridge) cleared the hang. We later fixed an unrelated charset bug for ISO‑8859‑1 responses, but that was not the root cause of the hang.
- **Takeaway:** When every tool call starts failing immediately, restart the hosting agent or bridge process first. Then inspect the MCP logs for the most recent successful run to confirm whether the server stopped responding.

## Stale Daemon Binary / Capability Mismatch

- **Symptom:** MCP returns errors like `daemon backend <...> does not advertise action support (stale daemon; restart required)`.
- **Why it happens:** MCP now checks daemon-advertised capabilities via `ping`. If an older daemon binary is still running, newer actions are rejected.
- **Resolution:**
  - Stop existing `roderik` daemon/client processes.
  - Restart MCP so it lazily starts fresh managed sessions.
  - Re-run the failing call.
- **Takeaway:** After updating binaries, always restart long-running daemon sessions before validating new MCP features.

## Backend Routing Confusion (Headless vs Desktop)

- **Symptom:** Calls fail with backend/session override errors.
- **Why it happens:** MCP is now single-backend per server process (`mcp-headless` or `mcp-desktop`), so routing overrides are rejected.
- **Resolution:** Start the correct MCP server for your target context and remove `backend`/`session` override args from `agent_run` payloads.
- **Takeaway:** Backend selection is a startup choice now, not a per-call argument.

## Markdown Heading Regression Test

Use this quick sanity check when confirming markdown capture renders heading levels correctly:

1. `agent_run` with `{"command":"load_url","args":{"url":"https://traumwind.de/music/"}}`.
2. `agent_run` with `{"command":"capture_markdown"}`.
3. `agent_run` with `{"command":"run_js","args":{"script":"..."}}` where script is:
   ```js
   (() => Array.from(document.querySelectorAll('h1,h2,h3,h4,h5,h6')).map(h => ({ tag: h.tagName, text: h.textContent.trim() })))()
   ```
4. Compare the markdown output: “The Joy of Noise” should appear as `##`, while tracks such as “Ecliptic 1972-B” render as `###`. If all headings collapse to a single `#`, the regression is back.

# MCP Troubleshooting Notes

This page collects recurring MCP issues for the current split MCP command-bus servers:
- `roderik mcp-headless` for Linux/headless automation
- `roderik.exe mcp-desktop` for Windows interactive desktop automation

The compatibility `roderik mcp` command starts the headless server. In production, these MCP servers still forward browser work through the agent client/daemon transport, so both the MCP process and any resident daemon matter during debugging.

## Wrong MCP Server / Backend Override Assumptions

- **Symptom:** A desktop-only action is run against `mcp-headless`, or callers try to pass `backend` / `session` overrides via `agent_run` and get a routing error.
- **Why it happens:** MCP is now single-backend per server process. Server choice happens at startup, not per call.
- **What to do:**
  - Start `roderik mcp-headless` for Linux/headless work.
  - Start `roderik.exe mcp-desktop` for Windows interactive Chrome.
  - Treat `roderik mcp` as a headless compatibility alias.
  - Remove `backend` / `session` overrides from MCP `agent_run` payloads.

## Fresh Binary But Old Behavior

- **Symptom:** The MCP process is fresh, but desktop behavior still looks like an older build.
- **Why it happens:** `mcp-desktop` can reconnect to a resident `agent-daemon` that predates the latest binary.
- **What to do:**
  - Stop existing `roderik` / `roderik.exe` / `agent-daemon` processes.
  - Restart the MCP host after rebuilding.
  - Confirm the daemon command line and log file path match the current session (`mcp-headless` or `mcp-desktop`).

## go-rod Helper Functions Missing

- **Symptom:** `TypeError: functions.selectable is not a function` (or any other `functions.<name>` is undefined) when running Rod-powered tools.
- **Why it happens:** Rod injects a JavaScript helper bundle into each browsing context. After navigation or frame swaps Chrome occasionally discards those helpers while Rod continues to call them.
- **Mitigations:**
  - Prefer Rod's high-level selectors (`page.Elements("h1,h2")`, `el.Text()`, etc.) so Rod can re-inject helpers automatically.
  - Wrap custom JS calls in retry logic that refreshes the context when a helper is missing.
  - Re-initialize the helper bundle after navigation if you must keep using direct helper calls.

## Web Browser Tools Hang After Heavy Use

- **Observed:** October 7, 2025
- **Trigger:** Repeated markdown capture calls on large sites caused subsequent MCP calls to fail instantly with "tool call failed".
- **What we saw:**
  - `roderik-mcp.log` stopped logging entirely after the last successful call.
  - Deleting the Chrome `user_data` profile did not help.
  - Even `shutdown` failed, which indicated that the bridge connection itself was dead.
- **Resolution:** Restarting the Codex CLI agent (the process hosting the MCP bridge) cleared the hang. We later fixed an unrelated charset bug for ISO-8859-1 responses, but that was not the root cause of the hang.
- **Takeaway:** When every tool call starts failing immediately, restart the hosting agent or bridge process first. Then inspect the MCP log before assuming page-level corruption.

## Stale Daemon Advertised Capabilities

- **Symptom:** MCP returns errors like `daemon backend <...> does not advertise action support (stale daemon; restart required)`.
- **Why it happens:** MCP checks daemon-advertised capabilities via `ping`. If an older daemon binary is still running, newer actions are rejected.
- **Fix:**
  - Stop existing `roderik` daemon/client processes.
  - Restart the daemon from the current build.
  - Re-run the MCP command after the fresh daemon is up.
- **Takeaway:** After updating binaries, always restart long-running daemon sessions before validating new MCP features.

## Routing Override Errors

- **Symptom:** `agent_run` fails with errors complaining that `backend` or `session` overrides are unsupported.
- **Why it happens:** MCP is single-backend per server process (`mcp-headless` or `mcp-desktop`), so routing overrides are rejected.
- **Fix:**
  - Start the correct dedicated server for the work you want to do.
  - Remove routing overrides from the request payload.

## Chromium Won't Start: ffmpeg Library Mismatch (Alpine/WSL2)

- **Observed:** September 24, 2026
- **Symptom:** Every test or action that launches the local Chromium fails with `Error relocating /usr/lib/libavcodec.so.62: av_csp_approximate_eotf_gamma: symbol not found` (plus `av_alpha_mode_name`). The four Chromium-launching macro tests (`TestPagesGlobalNoSession`, `TestUseGlobalNoSession`, `TestCloseTabGlobalNoSession`, `TestMouseMoveGlobalNoSession`) and the capture-pdf tests fail, and `chromium --version` fails the same way. Desktop sessions attached to Windows Chrome are unaffected, so live work keeps running while this is broken.
- **Why it happens:** Alpine builds Chromium against the system ffmpeg libraries, and a partially applied upgrade left the ffmpeg-8 subpackages on different versions: `ffmpeg-libavcodec` at 8.1.2-r1 against `ffmpeg-libavutil` / `ffmpeg-libswresample` at 8.0-r4. `libavcodec.so.62.28.102` needs symbols that the installed `libavutil.so.60.8.100` does not export, so musl's loader aborts before Chromium starts. The sonames match, so this is not the loader picking a wrong library - the correct library is too old. The coexisting ffmpeg6 generation (`libavcodec.so.60`) is normal and not the cause.
- **Diagnose:**
  - `apk list -I 'ffmpeg*' | sort` - look for mixed versions across the ffmpeg-8 subpackages.
  - `nm -D /usr/lib/libavutil.so.60 | grep <missing symbol>` - proves the symbol is absent.
  - `readelf -d /usr/lib/libavcodec.so.62.* | grep NEEDED` - shows which libavutil generation the codec wants.
- **Fix:** `apk upgrade ffmpeg-libavutil ffmpeg-libswresample` (8.0-r4 -> 8.1.2-r1, `libavutil.so.60.26.102`). `chromium --version` answers again and the tests pass. `/usr/bin/ffmpeg` and `ffprobe` come from the ffmpeg6 packages and keep working throughout, so clip verification and transcription are never affected.
- **Takeaway:** When several unrelated Chromium-launching tests fail at once with a relocation error, check the ffmpeg subpackage versions before suspecting a code regression - it looks like a regression but is environmental. Re-run the three diagnose commands after any partial upgrade.

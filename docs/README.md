# Documentation index

Roderik has two run modes since December 2026: `agent-client`/`agent-daemon` and
the MCP servers `mcp-headless`/`mcp-desktop` (plus the `mcp` alias). The REPL,
the AI mode and the direct `roderik <url>`, `roderik screenshot` and
`roderik pdf` commands are gone. The goja macro engine stays.

## Operation

Documents that describe behaviour the current binary really has.

- `mcp-troubleshooting.md` - operation and failure analysis for the MCP servers
- `mcp-playbooks.md` - Messenger DOM, voice capture, desktop upload
- `messenger-conversation-export.md` - full conversation export with audio
- `desktop-attach-debug-port-and-bot-signals.md` - attaching to Windows Chrome
- `desktop-reliability-harness.md` - the desktop reliability test harness
- `profile-management-plan.md` - profile directories and flags
- `capture-notes.md` - screenshots, PDFs and markdown captures
- `network-activity-notes.md` - network list, save and logging switches
- `stealth-mode-notes.md` - stealth launcher settings
- `duckduckgo-challenge.md` - handling DuckDuckGo bot challenges
- `js-extract-cookbook.md` - JavaScript snippets for extraction
- `technical-debt.md` - open cleanups, including what the slimming closed

## Specifications and reference

Architecture notes that still match the code, even where they describe work in
progress.

- `agent-daemon-client-spec.md` - protocol between daemon and client
- `agent-client-credentials-spec.md` - local-only credential handling
- `mcp-agent-parity-matrix.md` - MCP command to agent-client mapping
- `mcp-headings-verification.md` - heading extraction check
- `goja-macro-engine-plan.md` - macro engine design
- `goja-macro-engine-phase2-plan.md` - macro engine stage 2
- `goja-macro-engine-poc-plan.md`, `goja-macro-engine-poc-task-breakdown.md` -
  proof-of-concept build notes

## Historical

Kept as a record. Commands in these files may no longer exist.

- `wsl-windows-legacy.md` - the old WSL-to-Windows attachment flow
- `messenger-graphql-rnd.md` - Messenger GraphQL research notes
- `easycon-agent-client-shortest-path.md`, `dropbox-desktop-agent-shortest-path.md`
  - walkthroughs against single sites
- `feature_search_navigation.md` - the REPL element search that was removed
- `shadow-dom-cdp-fill-plan.md` - the plan behind `fill-form-cdp`
- `user-flow-recording-plan.md` - planned record/replay, not implemented
- `gsd-browser-adoption-roadmap.md` - adoption roadmap
- `review-2026-04-24-gpt54.md` - an external review snapshot
- `plans/` - project plans with their progress files
- `notes/` - dated findings from individual sessions

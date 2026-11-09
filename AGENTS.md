# Repository Guidelines

## Project Structure & Module Organization
- `cmd/` holds Cobra commands and browser orchestration (`root.go`, `mcp.go`).
- `duckduck/` provides external API helpers; `test/` contains scenario fixtures.
- `assets/` stores static resources such as reference HTML and JSON.
- Executables are built from `main.go`; user data profiles live in `user_data/` during runtime.

## Build, Test, and Development Commands
- `go build ./...` — compile the CLI and verify module wiring.
- `GOCACHE=$(pwd)/.cache GOMODCACHE=$(pwd)/.modcache go test ./...` — run unit and integration tests using local caches (required when network egress is blocked).
- `./cache-and-test.sh` — populate `.cache`/`.modcache` and invoke `go test ./cmd/...` without external network access; **agents should default to this helper** so we avoid repeating manual cache setup instructions.
- `./roderik <url>` — launch the interactive browser session against a target URL.
- `go run . mcp-headless` — start the dedicated headless MCP server over stdio.
- `go run . mcp-desktop` — start the dedicated desktop MCP server over stdio.

## Coding Style & Naming Conventions
- Follow idiomatic Go style with tabs for indentation; run `gofmt -w <files>` before committing.
- Keep exported identifiers descriptive (`PrepareBrowser`, `LoadURL`) and prefer package-scoped helpers for shared logic.
- Log messages should include subsystem prefixes, e.g., `[MCP] shutdown requested`.
- Keep comments high-signal: explain intent, not syntax.

## Entwicklungs-Prozess (für Agenten)

Jede Änderung läuft in dieser Reihenfolge, kein Schritt ist optional.

1. Planen: Code lesen, Absicht mit Martin klären. Noch kein Code, keine Delegation.
2. Spec und Aufgaben: was muss am Ende gelten, zerlegt in Aufgaben von 2 bis 5 Minuten,
   eine Sache pro Aufgabe, Blätter zuerst.
3. Delegieren: jede Aufgabe an ein frisches Kind mit vollem Kontext (Spec, vorhandene
   Helfer, Testbefehl, Konventionen). Danach prüft ein getrenntes Kind erst die Spec,
   dann die Qualität. Vor jedem Auftrag die Frage: hat das Kind den Auftrag gesehen?
   Perception: Wahrnehmung ausrichten. Motivation: Commitment und Ausreden-Tabelle.
   Capability: zerlegen oder anderes Modell.
4. Test zuerst: RED, GREEN, REFACTOR. Kein Produktivcode ohne fehlschlagenden Test.
5. Commit pro Aufgabe, mit Ticketnummer.

Details: Skill `delegate-agent-loop` (Rollen-Templates und `references/perception-first.md`),
Skill `test-driven-development`. Ticket-Ablauf hier: kein Ticket-System; Aufgaben kommen aus
der Anfrage, der Commit nennt die Änderung.

## Testing Guidelines
- Primary framework is Go’s standard `testing` package; use `_test.go` suffixes colocated with source files.
- Structure test names as `Test<Component><Behavior>` (e.g., `TestPrepareBrowserFallback`).
- Use temporary directories for browser profile tests to avoid clobbering `user_data/`.
- Record observed flakes in `docs/` or issue tracker with reproduction commands.

## Commit & Pull Request Guidelines
- Use short imperative commit subjects (`Handle Chrome profile locking for concurrent runs`).
- Include a brief body when touching multiple areas: list rationale, risk mitigation, and follow-up tasks.
- Pull requests should link relevant issues, summarize user-visible impact, and attach logs or screenshots for UI/browsing changes.
- Verify `go test ./...` (or document cache/network blockers) before requesting review; note any skipped tests explicitly.

## Chromium Launch Profiles
- Prefer the shared `user_data/` profile; the launcher now auto-falls back to disposable profiles for parallel sessions—retain this behavior in future changes.
- Always remove temporary profile directories in deferred cleanup paths to prevent lock conflicts.

## WSL2 ↔ Windows Chrome Attachment
- Use the `--desktop` flag (`roderik --desktop <url>`) to attach to the Windows Chrome instance. Running the native `roderik.exe` on Windows avoids WSL firewall issues; see `docs/profile-management-plan.md` for profile selection and naming plans, and `docs/wsl-windows-legacy.md` for the older WSL-only workflow.
- MCP now follows the same split: use `roderik mcp-headless` for Linux/headless automation and `roderik.exe mcp-desktop` for Windows interactive Chrome. The compatibility `mcp` command starts the headless server; backend overrides are not part of the dedicated MCP flow.
- `--profile` selects (or, if omitted, interactively prompts for) the Chrome profile; when provided it also seeds the default window title, while `--profile-title` can override the label written into Chrome’s `Local State`.
- Navigation hooks reset the active element after each page load; commands like `search`, `elem`, and `click` now track the desktop browser when you navigate in the GUI. If a real click times out, the shell falls back to the element’s `href` so link traversal continues.
- `type` accepts multiple words and strips optional wrapping quotes before sending keys, matching common CLI usage (e.g., `type "roderik browser"`).
- When native typing stalls (common in desktop attach mode), the CLI falls back to injecting the value via JavaScript and dispatching `input`/`change` events, keeping form fields in sync.
- When native clicks or typing time out, the CLI retries in page JavaScript: anchors trigger `href` navigation; other controls synthesize `click`/`input` events so desktop sessions stay responsive.
- Avoid calling DevTools tools that assume “network idle” (e.g., `Page.MustWaitIdle`) against long-lived pages; they now wait only for the initial load event to prevent `context deadline exceeded` errors.

## Windows Builds
- Cross-compile the CLI with `GOOS=windows GOARCH=amd64 GOCACHE=$(pwd)/.cache GOMODCACHE=$(pwd)/.modcache go build -o roderik.exe .`; the cached module directories avoid sandbox DNS restrictions.
- Run the resulting `roderik.exe --desktop <url>` from PowerShell or Command Prompt. Because it attaches directly to the Windows Chrome DevTools socket, no WSL tunneling is required—just ensure port 9222 stays open as described above.

## MCP Messenger DOM Walk Playbook
- Load Facebook with `gui-browser/load_url` and let the user bring the desired Messenger thread into view.
- Confirm iframe content is reachable by running `gui-browser/head` (e.g., `{"level":"4"}`) and looking for timestamp headers like “Today at 3:24 PM”.
- Use `gui-browser/run_js` to iterate `div[role="row"]` nodes: treat rows with `h4` as timestamp markers, and for other rows capture the sender from the first direct `span`, message text from `div[dir="auto"]` spans, and audio durations via `row.innerText` regex checks.
- Return an array of `{sender, timestamp, text?, audioDuration?}` objects (slice as needed) to report the latest messages.
- Scrolling older history DOES work: find the scroll container inside `[role="main"]` (computed `overflow-y auto|scroll` and `scrollHeight > clientHeight`), tag it with an id, then step `scrollTop -= 700..900` with ~1.3 s pause between steps. Growing `scrollHeight` proves older pages are loading. Mouse wheel and small `scrollBy` on the window hit the wrong element and are the reason older items looked unreachable. Use `row.outerHTML` captures when you need to inspect structure before extracting new fields.
- Prefer `[data-message-id]` elements over `div[role="row"]` and join the numeric message id against the client's local IndexedDB registers (`messenger_web_fts_v1_*` / `ftsIndexV3`, `reverb_v1_*` / `message`) for millisecond timestamps: the visible labels ("Wednesday 2:25pm") are ambiguous within a week, and voice messages carry no text at all. The list is virtualised and drops the newest range once you page far up - for current messages reload the page and harvest immediately.
- Full procedure incl. audio capture and verification: `docs/messenger-conversation-export.md` (Hermes skill `messenger-chat-export`).

## MCP Messenger Voice Capture Playbook
- Ensure network logging stays enabled (`network_set_logging` with `{"enabled":true}` or `roderik netlog enable`) before triggering playback so audio fetches land in the structured log.
- Reuse the DOM walk script to identify the target voice messages and jot down sender, timestamp, and duration for filename metadata.
- Play the clip to force a fresh `Media` request; cached clips sometimes require a second play to register.
- Call `network_list` with filters like `{"type":["Media"],"mime":["audio"],"limit":20}` to surface recent audio fetches, then match by `response_timestamp`/URL against the DOM data.
- Save each clip with `network_save`, supplying the matched `request_id` plus `filename_prefix` (sender), `filename_timestamp` (true), `timestamp_format` (e.g., `2006-01-02_150405`), and `filename_suffix` (e.g., `voice` or duration). Files drop into `user_data/downloads/`; repeat per clip to adjust labels.

### Bulk Download & Labeling (verified route, 2026-09-24)
- Do not pair DOM order with `network_list` order: blob bodies are not retrievable via `network_save` ("No resource with given identifier found"), and replaying an older clip reshuffles the entry order, which produced 12 identical 22 KB files in the first attempt.
- Grant downloads once per browser session: `roderik agent-client allow-downloads "C:\Users\<user>\Downloads"` (macro global `allow_downloads(path)`, daemon action `allow-downloads`). Chrome drops every automatic download after the first one per site, silently.
- Per voice bubble: install a hook on `HTMLMediaElement.prototype.play` that records `this.src` and sets `this.muted = true`; `scrollIntoView({block:"center"})` on the bubble; read the play button's `getBoundingClientRect()`; `mouse_click(x, y)` (a JS `.click()` does not start playback); take the first unseen `blob:` URL from the play log; `fetch()` it in the page and save it through an `<a download>` anchor named `<tag>_<hhmm>_<sender>_<duration>_<messageId>.ogg`.
- Verify each file: `OggS` magic plus `ffprobe` duration within ~2 s of the duration shown in the bubble. Identical sizes across different clips mean a stale blob URL was saved.
- Work in batches of ~12 clips per macro call (macro timeout 240 s) and keep progress in the page; reset the progress markers before re-running, because page state survives a daemon restart.

## Sprache

- Diese Regel gilt für CODE: Bezeichner, Funktionsnamen, Schalter,
  Fehlermeldungen, alles was das Programm auf stdout und stderr ausgibt, und
  Code-Kommentare sind englisch.
- Fortschritts- und Lernnotizen (progress.txt, learnings.txt) gelten als
  Code-Dokumentation und folgen der Projektsprache, also Englisch. Bestehende
  Einträge dürfen bleiben, wie sie sind; neue werden englisch geschrieben.
- INHALTE bleiben in ihrer Sprache, in der Regel Deutsch: Storys, Kanon,
  Coaching-Material, Bazaarat-Texte, Notizen, Design- und Plandokumente.
- Commit-Nachrichten dürfen deutsch bleiben.

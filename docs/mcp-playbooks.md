# MCP Playbooks

These playbooks assume the current MCP command-bus model:

- Discover capabilities with `agent_help`
- Execute with `agent_run` (`command` + optional `args`)
- Pick server by startup command:
  - `roderik mcp-headless` for Linux headless automation
  - `roderik.exe mcp-desktop` for Windows headed desktop co-working
- `duck` / `yttrans` are client-only and do not require browser daemon routing
- Browser-coupled commands run on the server's fixed backend; backend/session override args are rejected.

## Desktop Co-Working (Dropbox Upload)
- Goal: operator logs in manually, then agent continues in that same desktop Chrome profile/session.
- Start Windows desktop MCP (`roderik.exe mcp-desktop`) and keep a single host/client attached.
- First browser command:
  - `agent_run` with `{"command":"open","args":{"url":"https://www.dropbox.com/home"}}`
- Confirm before login handoff:
  - `agent_run` with `{"command":"get","args":{"field":"url"}}`
  - `agent_run` with `{"command":"snapshot"}`
- Operator performs interactive login (including 2FA/captcha) in that visible Chrome window.
- Agent resumes with the same desktop MCP server:
  - locate upload button via `snapshot`/refs
  - click upload UI
  - select target flow (upload file/upload folder)
  - complete post-upload verification (filename present in page, success toast, or updated listing)
- Guardrails:
  - Keep one desktop MCP server/session stable through the entire run.
  - Do not mix headless and desktop MCP servers in the same task unless you explicitly need both contexts.

## Messenger DOM Walk
- Load Facebook with `agent_run` + `load_url` and have the operator open the target conversation.
- The accessible `[role="row"]` walk is superseded: rows are virtualised and the timestamps in them are relative ("Wednesday 2:25pm"), which is ambiguous within a week. Harvest `[data-message-id]` elements instead and join the numeric message id against the client's local registers (`messenger_web_fts_v1_*` / `ftsIndexV3`, `reverb_v1_*` / `message`) to get millisecond timestamps.
- Text per bubble: `div[dir="auto"]` that is not under `[aria-hidden="true"]`; filter the hidden live-region strings ("Enter, Message sent", "Seen by"). Voice bubbles are marked by a `[role="button"][aria-label="Play"]` and carry a leading `\d+:\d{2}` duration in `innerText`.
- Scrolling older history DOES work: find the scroll container inside `[role="main"]` (computed `overflow-y auto|scroll` with `scrollHeight > clientHeight`), tag it, then step `scrollTop -= 700..900` with ~1.3 s pause. Growing `scrollHeight` proves older pages are loading. A mouse wheel or a small `scrollBy` on the window hits the wrong element and is why older items first looked unreachable.

## Messenger Voice Message Capture
- Playback only starts from a trusted click: CDP `mouse_click` on the play button's coordinates after `scrollIntoView({block:"center"})`. A JavaScript `.click()` leaves the button on "Play" and requests nothing.
- Hook `HTMLMediaElement.prototype.play` first (also set `this.muted = true`): the player uses a detached audio element (`new Audio()`, never in the DOM) whose `blob:` src is the clip. Take the first blob URL not seen before - it belongs to the clip you clicked.
- Fetch that blob URL in the page context to get the decrypted Ogg bytes and save them through an `<a download>` anchor. `network_save` cannot help here: blob bodies are not retrievable ("No resource with given identifier found"), and the newest `Media` entry in `network_list` may be the stale URL of a previously played clip.
- Chrome allows exactly ONE automatic download per site; every further one is dropped silently. Grant downloads with the daemon action `allow-downloads <dir>` (CLI) or the macro global `allow_downloads(path)` before the first save.
- Verify every clip: `OggS` magic plus `ffprobe` duration within ~2 s of the duration shown in the bubble. Identical sizes for different clips mean a stale blob URL was saved.
- Work in batches of about 12 clips per macro call (macro timeout 240 s) and keep the progress markers in the page. Reset them before a re-run: the page state survives a daemon restart.

> Full procedure, pitfalls and the verification numbers of the first complete run:
> `docs/messenger-conversation-export.md` (skill: `messenger-chat-export`). The older
> GraphQL-only R&D notes stay in `docs/messenger-graphql-rnd.md` for history; E2EE
> threads carry no cleartext in their traffic, so GraphQL is not a text source.

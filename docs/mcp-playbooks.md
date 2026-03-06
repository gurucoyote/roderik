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
- Agent resumes with desktop backend only:
 - Agent resumes with the same desktop MCP server:
  - locate upload button via `snapshot`/refs
  - click upload UI
  - select target flow (upload file/upload folder)
  - complete post-upload verification (filename present in page, success toast, or updated listing)
- Guardrails:
  - Keep one desktop MCP server/session stable through the entire run.
  - Do not mix headless and desktop MCP servers in the same task unless you explicitly need both contexts.

## Messenger DOM Walk
- Load Facebook with `agent_run` and `{"command":"load_url","args":{"url":"https://www.facebook.com/messages"}}` and have the operator open the target conversation.
- Verify the iframe/content is reachable by running `agent_run` with `{"command":"snapshot"}` and checking for timestamp headers such as “Today at 3:24 PM”.
- Use `agent_run` with `{"command":"run_js","args":{"script":"..."}}` to scan `div[role="row"]` elements:
  - Rows containing an `h4` are timestamp separators; cache their text for the messages that follow.
  - For other rows, read the sender from the first direct `span`, collect any message bodies from `div[dir="auto"]` spans, and detect audio clips by matching `row.innerText` against a `\d+:\d{2}` duration or by checking for audio controls.
  - Return an array of entries shaped like `{sender, timestamp, text?, audioDuration?}` and slice/filter as needed before presenting to the user.
- If the desired message hasn’t rendered yet, note that our scrolling attempts (`mouse wheel` or small JS `scrollBy`) currently fail to load older history; a working fallback is still outstanding.
- When the DOM layout is unclear, capture `row.outerHTML` with `run_js` to inspect structure before refining selectors.

## Messenger Voice Message Capture
- Before playback, make sure network logging is on via `agent_run` with `{"command":"network_set_logging","args":{"enabled":true}}` (or CLI `roderik netlog enable`).
- Run the Messenger DOM walk (`run_js`) to locate target voice rows and note `{sender, timestamp, audioDuration}`.
- Trigger Messenger to stream the clip (e.g., press the play button). The first fetch usually arrives as a `Media` resource with an `audio/*` MIME type; if it was cached earlier, replaying forces Chrome to re-request it and emit a fresh log entry.
- List matching requests with `agent_run` + `network_list` — typical filter payload: `{"type":["Media"],"mime":["audio"],"tail":true,"limit":20}`. Verify `response_timestamp` and duration align with DOM metadata.
- Persist each clip via `agent_run` + `network_save`, passing `request_id` plus naming options (`filename_prefix`, `filename_timestamp`, `timestamp_format`, `filename_suffix`). Example args: `{"request_id":"1234.5","filename_prefix":"alice","filename_suffix":"voice","filename_timestamp":true,"timestamp_format":"2006-01-02_150405"}`.
- Saved files default to `user_data/downloads/`; repeat the `network_save` call per voice message so each gets the correct sender/time label. If multiple clips share the same sender, rerun with updated suffixes rather than relying on one bulk save.

> For a deeper R&D experiment that mines Messenger’s existing GraphQL traffic (still only observing what the browser already fetched) to improve labeling and timestamping of voice messages, see `docs/messenger-graphql-rnd.md`.

### Messenger Voice Message Bulk Download & Labeling
- With Messenger open on the desired thread, run `run_js` that collects voice bubbles in page order, capturing timestamp label, derived slug (`timestampKey`), and duration. Store this list for pairing.
- Call `network_list` with `{"mime":["audio"],"type":["Media"],"limit":N,"tail":false}` (`N` = voice bubble count) to retrieve audio requests in chronological order. Confirm counts match; if not, replay clips until they do.
- Zip the DOM list with the network entries top-to-bottom. For each pair, build a full filename like `pe_today-at-4-52pm_order06_00m56s.ogg` and pass it via the `filename` argument to `network_save`; otherwise the default base (`get_<requestID>`) will stay in the middle of the name. Keep `filename_timestamp` off, since the timestamp is already encoded in the slug. **Caution:** Messenger can re-request older clips when you replay them, reshuffling their appearance in `network_list`; re-run the DOM extraction after any playback and double-check pairing before saving.
- Saved clips land under `user_data/downloads/` (e.g., `C:\Users\<user>\AppData\Roaming\roderik\user_data\downloads`). Verify file sizes roughly match expectations (longer clips → larger files). Re-run `network_save` if any were missing bodies.
- Record the mapping (order, request ID, timestamp, duration, file path) so operators can trace each audio file back to its chat bubble.

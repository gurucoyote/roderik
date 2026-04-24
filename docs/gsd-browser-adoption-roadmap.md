# gsd-browser Adoption Roadmap for Roderik

## Goal

Adopt the highest-value product ideas from `gsd-browser` into `Roderik` without copying Rust implementation details or weakening Roderik's cleaner internal boundaries.

Guiding principle:
- borrow behavior, workflow design, and JS heuristics
- re-implement against `rod`
- do not transliterate Chromiumoxide-specific code

Relevant existing Roderik foundations:
- client/daemon split in `cmd/agent_client.go`, `internal/agent/client`, `internal/agent/daemon`
- AX snapshot/ref model in `internal/agent/snapshot`
- desktop/headless dual-mode runtime
- MCP already layered over the agent workflow

## Recommended Priority Order

1. `find-best` + `act`
2. `analyze-form` + `fill-form`
3. snapshot semantic modes
4. settle-and-capture as a standard daemon pattern
5. action timeline
6. stronger page/frame registry
7. assertions
8. batch/composite commands
9. defer visual diff / HAR / trace / network mocking
10. defer auth vault

## Phase 1: `find-best` and `act`

### Why first

This is the highest payoff feature uplift.

It gives the agent a semantic layer above raw selectors/refs:
- `submit_form`
- `accept_cookies`
- `auth_action`
- `next_step`
- `pagination_next`
- `dismiss`
- `search_field`

This fits Roderik well because the hard part is not browser-library-specific. It is mostly:
- DOM candidate collection in JS
- heuristic scoring
- command dispatch to existing click/focus/fill primitives
- settle after action

### Proposed CLI

```bash
./roderik agent-client find-best --intent submit_form
./roderik agent-client find-best --intent accept_cookies --scope "#modal"
./roderik agent-client act --intent submit_form
./roderik agent-client act --intent search_field
```

### Proposed protocol actions

- `find-best`
- `act`

### Proposed internal placement

- `internal/agent/intent/`
  - `intent.go`
  - `score.go`
  - `score_test.go`
- daemon wiring in `internal/agent/daemon`
- CLI parsing in `cmd/agent_client.go` and `internal/agent/client/parse.go`

### Response shape

`find-best`:
- `intent`
- `candidates[]`
  - `selector`
  - `text`
  - `role`
  - `score`
  - `reasons[]`

`act`:
- `intent`
- `matched`
- `action`
- `target`
- `settle`
- `state`

### Implementation notes

- Reuse the `gsd-browser` pattern: scoring is JS-heavy, execution is daemon-side.
- Keep intents closed and explicit. Do not accept arbitrary natural-language intent names in phase 1.
- Prefer selector-based resolution first, then optionally enrich with refs later.
- After `act`, always perform settle-and-capture.

### Acceptance criteria

- `find-best` returns ranked candidates for at least 8 fixed intents.
- `act` can click or focus the top candidate deterministically.
- JSON output is stable enough for MCP/tool use.
- Failing to find a match returns a structured miss, not a vague CLI error.

### Estimated difficulty

Low to medium.

This is mostly product logic and JS heuristics, not risky daemon surgery.

## Phase 2: `analyze-form` and `fill-form`

### Why second

This is the next strongest leverage point for real automation.

It reduces a large class of brittle agent interactions into a structured flow:
- inspect form fields
- identify field names in a human way
- fill values by label-like identifiers
- optionally submit

### Proposed CLI

```bash
./roderik agent-client analyze-form
./roderik agent-client analyze-form --selector "#login"
./roderik agent-client fill-form --values '{"Email":"a@b.com","Password":"secret"}'
./roderik agent-client fill-form --selector "#signup" --values '{"Country":"DE"}' --submit
```

### Proposed protocol actions

- `analyze-form`
- `fill-form`

### Proposed internal placement

- `internal/agent/forms/`
  - `analyze.go`
  - `fill.go`
  - `forms_test.go`
- daemon handler wiring in `internal/agent/daemon`

### Resolution strategy

Phase 1 field resolution priority:
1. associated label text
2. `name`
3. `placeholder`
4. `aria-label`

Later expansions:
- legend / fieldset grouping
- checkbox/radio semantics
- select option matching by label/value

### Response shape

`analyze-form`:
- `form_selector`
- `field_count`
- `fields[]`
  - `selector`
  - `type`
  - `label`
  - `name`
  - `placeholder`
  - `required`
  - `options[]` for selects
- `submit_buttons[]`

`fill-form`:
- `filled[]`
- `skipped[]`
- `submitted`
- `settle`
- `state`

### Implementation notes

- Do not re-implement low-level typing logic in the forms package.
- Resolve field metadata first, then dispatch through existing fill/type/select/check primitives.
- Return partial success data when possible.
- Keep the daemon responsible for the full transaction so MCP and CLI both benefit.

### Acceptance criteria

- `analyze-form` correctly identifies common login/signup forms.
- `fill-form` can fill text, password, checkbox, and select controls.
- `--submit` clicks the best submit candidate once.
- Missing fields are reported explicitly.

### Estimated difficulty

Medium.

Still mostly borrowable product logic with limited protocol expansion.

## Phase 3: Snapshot Semantic Modes

### Why third

Roderik already has a strong AX-based snapshot engine. The next improvement is not a new snapshot engine, but multiple useful views over the same captured structure.

### Proposed CLI

```bash
./roderik agent-client snapshot --mode interactive
./roderik agent-client snapshot --mode form
./roderik agent-client snapshot --mode dialog
./roderik agent-client snapshot --mode navigation
./roderik agent-client snapshot --mode headings
./roderik agent-client snapshot --mode visible-only
```

### Proposed changes

Extend snapshot params with:
- `mode string`
- optional `limit`
- optional `selector`

### Proposed internal placement

- extend `internal/agent/snapshot/options.go` or current options parsing
- add filtered renderers in `internal/agent/snapshot`

### Implementation notes

- Keep one capture path and multiple output filters.
- Avoid forking the snapshot engine into unrelated code paths.
- `interactive` remains the default mode for backward compatibility.

### Acceptance criteria

- snapshot modes produce materially different and useful outputs.
- refs remain stable within a generation regardless of mode.
- JSON output includes the selected mode.

### Estimated difficulty

Low.

This is a clean extension of existing snapshot infrastructure.

## Phase 4: Standardize Settle-and-Capture

### Why fourth

Today Roderik already has retries and state checks, especially around desktop operation. What it lacks is a systematic post-action contract.

Every meaningful action should be able to follow the same pattern:
1. execute
2. detect DOM/network stability
3. capture compact state
4. return structured verification

### Proposed internal placement

- `internal/agent/daemon/settle.go`
- `internal/agent/state/compact.go` or similar

### Proposed response fragment

```json
{
  "settle": {
    "mode": "adaptive",
    "ms": 420,
    "reason": "quiet_window"
  },
  "state": {
    "url": "...",
    "title": "...",
    "focus": "..."
  }
}
```

### Implementation notes

- Use a small JS helper for mutation counting or page identity drift.
- Keep settle optional for commands where latency matters.
- Make it default for composite commands like `act` and `fill-form`.

### Acceptance criteria

- `act` and `fill-form` always return settle and compact state.
- retries and settle are not fighting each other.
- the compact state is small and cheap enough for MCP use.

### Estimated difficulty

Medium.

This touches daemon behavior broadly, but the concept is straightforward.

## Phase 5: Action Timeline

### Why fifth

An action timeline improves observability for:
- debugging agent runs
- MCP diagnostics
- flaky-page investigation
- user trust when automation goes wrong

### Proposed CLI

```bash
./roderik agent-client timeline
./roderik agent-client timeline --json
./roderik agent-client timeline --clear
```

### Proposed internal placement

- `internal/agent/history/timeline.go`
- `internal/agent/history/timeline_test.go`
- daemon-owned bounded FIFO in session state

### Suggested entry fields

- `id`
- `action`
- `params_summary`
- `started_at`
- `finished_at`
- `status`
- `before_url`
- `after_url`
- `warning_summary`
- `verification_summary`

### Implementation notes

- Keep it bounded.
- Store summaries, not huge payloads.
- Record timeline at daemon layer, not CLI layer.

### Acceptance criteria

- every browser-coupled action writes a timeline record.
- timeline output is concise and useful.
- failures preserve actionable context.

### Estimated difficulty

Medium.

Mostly state plumbing, not browser complexity.

## Phase 6: Strengthen Page and Frame Registry

### Why sixth

Roderik already exposes multi-page actions, but if semantic actions and composite workflows grow, page/frame management needs to become more explicit.

### Suggested scope

- clearer active page model
- explicit frame targeting
- page metadata cache
- improved sync behavior in desktop mode

### Proposed CLI additions

```bash
./roderik agent-client pages
./roderik agent-client use 2
./roderik agent-client frames
./roderik agent-client use-frame <id>
```

### Acceptance criteria

- actions can target the intended page and frame deterministically.
- desktop sync does not accidentally drift to the wrong tab.

### Estimated difficulty

Medium to high.

Useful, but not as immediately valuable as phases 1 through 5.

## Phase 7: Assertions

### Why seventh

Assertions move the tool from “browser control” toward “agent-grade automation with verification.”

### Proposed CLI

```bash
./roderik agent-client assert --text "Welcome"
./roderik agent-client assert --selector ".error" --missing
./roderik agent-client assert --url-contains "/dashboard"
```

### Proposed protocol action

- `assert`

### Suggested assertion types

- text present / absent
- selector present / absent / visible
- URL contains
- title contains
- element count comparator

### Acceptance criteria

- failure messages are precise and structured.
- JSON output contains machine-readable pass/fail.

### Estimated difficulty

Low to medium.

This is mostly command design plus evaluation plumbing.

## Phase 8: Batch / Composite Commands

### Why eighth

Once `find-best`, `fill-form`, and assertions exist, batching becomes valuable for reducing round trips and improving determinism.

### Proposed CLI

```bash
./roderik agent-client batch --file actions.json
./roderik agent-client batch '[{"action":"open","args":...},{"action":"assert","args":...}]'
```

### Design guardrails

- keep initial batch strictly sequential
- stop-on-fail by default
- emit per-step results
- settle only where needed

### Estimated difficulty

Medium.

The implementation is not hard, but the protocol and output design need discipline.

## Explicit Deferrals

### Visual diff / HAR / tracing / network mocking

These are real features, but they are not the best next move unless Roderik is being pushed toward a test-framework product.

Why defer:
- more artifact management
- more state complexity
- higher maintenance burden
- lower payoff than semantic action and form intelligence

### Auth vault

Do not prioritize this.

Roderik already has a stronger answer for many auth workflows: human-in-the-loop desktop mode.
A stored-secret subsystem adds security and UX burden that is not justified before the higher-value interaction layers are done.

## Concrete Ticket Breakdown

### Ticket A: Intent foundation
- add protocol actions `find-best` and `act`
- implement fixed intent enum
- implement candidate scoring in JS
- add daemon handler wiring
- add CLI help and JSON output tests

### Ticket B: Settle helper
- add reusable settle helper in daemon
- add compact post-action state capture
- return settle/state in `act`

### Ticket C: Form analysis
- add `analyze-form`
- return structured field metadata
- cover login and signup fixtures/tests

### Ticket D: Form filling
- add `fill-form`
- dispatch via existing fill/type/select/check behavior
- support `--submit`

### Ticket E: Snapshot modes
- extend snapshot options with `mode`
- add mode filters and renderer updates
- preserve ref semantics

### Ticket F: Timeline
- add bounded action timeline to daemon session state
- add `timeline` action and CLI output

### Ticket G: Assertions
- add `assert` action
- implement text/selector/url/title assertions
- emit structured pass/fail

### Ticket H: Batch
- add sequential batch executor
- add stop-on-fail behavior
- add machine-readable step results

## Recommended First Implementation Sequence

1. Ticket A: Intent foundation
2. Ticket B: Settle helper
3. Ticket C: Form analysis
4. Ticket D: Form filling
5. Ticket E: Snapshot modes
6. Ticket F: Timeline
7. Ticket G: Assertions
8. Ticket H: Batch

## Cross-Project Learnings: hermes-agent-go

Source: `/root/3rdparty/ai/hermes-agent-go` (Go, ~2300 LOC browser layer)

### P0 -- SSRF Prevention (Navigation Safety)

hermes-agent-go has `url_safety.go` with `IsSafeURL()` and `checkNavigationSafety()`:
- Blocks Loopback, Private (10.x, 172.16-31.x, 192.168.x), Link-Local, Multicast, Unspecified
- Blocks CGNAT range 100.64.0.0/10 (RFC 6598) -- not covered by net.IP.IsPrivate()
- Blocks cloud metadata hostnames: metadata.google.internal, metadata.goog
- Blocks non-HTTP schemes (file://, ftp://, etc.)
- Fails closed: DNS resolution failure = block
- DNS rebinding acknowledged as limitation (TOCTOU)

Roderik currently has zero SSRF protection on open/navigate actions.
This is the highest-priority security gap in MCP mode where an LLM agent
could be prompted to navigate to internal endpoints.

Proposed adoption for Roderik:
- add `internal/agent/safety/url_safety.go` (adapt from hermes-agent-go)
- integrate into handleOpen() in daemon.go
- integrate into handleNavigate if it exists
- make SSRF check opt-out for desktop mode (user is already local),
  mandatory for headless MCP mode

### P1 -- Tool Requirement Declarations

hermes-agent-go has `RequiresEnv []string` in its tool registry.
Each tool declares its runtime requirements (env vars like BROWSERBASE_API_KEY).
The registry checks availability at startup and gracefully disables
tools whose requirements are unmet.

Roderik's daemon actions are always registered regardless of runtime state.
A similar mechanism would let the daemon:
- declare which actions need a browser session vs client-only
- declare which actions need desktop vs work in headless
- expose capability differences in the ping response
- let MCP surface only the tools that are actually usable

Proposed adoption:
- add `Requires []string` to a daemon action descriptor
- extend `daemonSupportedActions()` to filter by runtime capability
- expose in ping response under `capabilities.actions`

### P2 -- BrowserBackend Interface Pattern

hermes-agent-go defines a `BrowserBackend` interface with two implementations:
- BrowserbaseBackend (cloud, requires API key)
- LocalBackend (local Chrome via CDP)

Roderik already has this split architecturally via daemon/client + headless/desktop.
But it is implicit in Config flags rather than expressed as an interface.
If Roderik ever adds a third mode (e.g. remote-CDP to another machine,
or Docker-attached Chrome), an explicit interface would help.

Current Roderik approach is fine for now. No action needed unless
a third backend is introduced.

### Not adopted from hermes-agent-go

- Browserbase cloud backend: contradicts Roderik's local-first philosophy
- Tool registry schema system: Roderik's MCP layer already has its own
  tool declaration via mcp-go, duplicating this would add complexity
- Vision tool (fal.ai): not relevant to Roderik's scope

## Revised Priority Order (incorporating hermes-agent-go findings)

0. SSRF prevention (P0 security, from hermes-agent-go) -- DONE: internal/agent/safety/ with CheckSSRF + SafeOpen, integrated in daemon handleOpen and CLI LoadURL
1. find-best + act -- DONE
2. analyze-form + fill-form
3. snapshot semantic modes -- DONE
4. settle-and-capture as a standard daemon pattern -- DONE
5. action timeline
6. stronger page/frame registry
7. assertions
8. batch/composite commands
9. tool requirement declarations (from hermes-agent-go, enables smarter capability reporting)
10. defer visual diff / HAR / trace / network mocking
11. defer auth vault

## Why this roadmap fits Roderik specifically

Roderik should not try to become a Rust clone of `gsd-browser`.
Its advantage is different:
- cleaner package boundaries
- stronger protocol discipline
- daemon/client split with session semantics
- desktop/shared-session mode (unique strength)
- DOM-mutation-based ref invalidation with generation counters

The right move is to import the best product ideas from both
`gsd-browser` and `hermes-agent-go` into Roderik's own architecture.

In short:
- steal semantic workflows (gsd-browser)
- steal DOM heuristics (gsd-browser)
- steal better command design (gsd-browser)
- steal SSRF prevention (hermes-agent-go)
- steal tool requirement declarations (hermes-agent-go)
- do not steal low-level implementation style from either project
- preserve Roderik's daemon/client and desktop/headless architecture

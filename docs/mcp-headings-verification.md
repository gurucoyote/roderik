# MCP Markdown Heading Verification

## Summary
- Verified MCP markdown capture via the current command-bus workflow (`agent_run` + `capture_markdown`).
- Heading depth is preserved when the page Accessibility pipeline is active (`H2` → `##`, `H3` → `###`).
- This check should be repeated in both backends (`headless`, `desktop`) when touching markdown/snapshot internals.

## Verification Steps
1. Call `agent_run` with `{"command":"load_url","args":{"url":"https://traumwind.de/music/"}}`.
2. Call `agent_run` with `{"command":"capture_markdown"}`.
3. Call `agent_run` with `{"command":"run_js","args":{"script":"(() => Array.from(document.querySelectorAll('h1,h2,h3,h4,h5,h6')).map(h => ({ tag: h.tagName, text: h.textContent.trim() })))()"}}`.
4. Compare markdown headings against DOM tags; `H2` items should render as `##`, `H3` as `###`.
5. Repeat with explicit backend routing for parity checks:
   - `{"command":"capture_markdown","backend":"headless"}`
   - `{"command":"capture_markdown","backend":"desktop"}`

## Follow-Up
- Keep the Accessibility domain enabled before inspecting nodes so heading semantics remain available to Markdown exporters.
- Extend regression coverage to ensure future refactors preserve heading depth.

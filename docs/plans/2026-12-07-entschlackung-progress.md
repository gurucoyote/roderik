# Entschlackung progress

State: 2026-12-07 18:38

## Decision
- The goja macro engine stays (Martin, 2026-12-07). Commits 69002a3 and 260e52a
  were reverted with 8114f4e; tickets roderik-c1z and roderik-tyh are cancelled.

## Done
- [x] Task 3 (roderik-3tp): cmd/mcp.go decoupled from internal/ai/tools, legacy MCP surface removed (579ad1b)
- [x] Task 4 (roderik-4g5): REPL mode and REPL-only cobra wrappers removed (3a2a42e)
- [x] Task 5 (roderik-h2m): AI mode, cmd/ai* and internal/ai removed (3a2a42e)
- [x] Task 6 (roderik-k52): orphaned legacy helpers removed (8db61ad)
- [x] Task 7 (roderik-529): netlog, capture, httpd, state removed (6204766)
- [x] Task 8 (roderik-c4y): cmd/root.go shrunk to 28 lines, help shows core commands only (see git log)
- [x] Task 9 (roderik-76m): go.mod cleaned, goja kept, windows build green (eaf022b)
- [x] Task 10 (roderik-wor): docs cleaned, AGENTS.md and README.md updated (59deeac)

## Cancelled
- [x] Task 1 (roderik-c1z): cancelled, macro engine stays
- [x] Task 2 (roderik-tyh): cancelled, macro wiring stays

## Open
- nichts offen. scripts/direct_review.py removed on 2026-12-07 (Martin: the planner replaces it).

## Build-Status
- `go build ./...` - PASS
- `go vet ./...` - PASS
- `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build` - PASS
- `go test ./...` - not run (user directive)

## Next task: none, all tickets closed

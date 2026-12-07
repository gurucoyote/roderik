# Entschlackung Fortschritt

Stand: 2026-12-07 18:10

## Entscheidung
- The goja macro engine stays (Martin, 2026-12-07). Commits 69002a3 and 260e52a
  were reverted with 8114f4e; tickets roderik-c1z and roderik-tyh are cancelled.

## Abgeschlossen
- [x] Task 3 (roderik-3tp): cmd/mcp.go decoupled from internal/ai/tools, legacy MCP surface removed (579ad1b)

## Entfallen
- [x] Task 1 (roderik-c1z): cancelled, macro engine stays
- [x] Task 2 (roderik-tyh): cancelled, macro wiring stays

## Noch offen
- [ ] Task 4 (roderik-4g5): remove REPL mode and REPL-only cobra wrappers
- [ ] Task 5 (roderik-h2m): remove AI mode and internal/ai
- [ ] Task 6 (roderik-k52): remove orphaned legacy helpers in cmd
- [ ] Task 7 (roderik-529): remove legacy root subcommands netlog, capture, httpd, state
- [ ] Task 8 (roderik-c4y): shrink cmd/root.go to minimal cobra container
- [ ] Task 9 (roderik-76m): clean go.mod/go.sum (goja stays), verify windows cross build
- [ ] Task 10 (roderik-wor): clean AI/REPL docs, update AGENTS.md and README.md

## Build-Status
- `go build ./...` - PASS (after revert 8114f4e)
- `go vet ./...` - PASS (after revert 8114f4e)
- `go test ./...` - not run (user directive)

## Naechster Task: roderik-4g5 (Task 4)

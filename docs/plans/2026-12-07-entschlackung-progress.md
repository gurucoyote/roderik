# Entschlackung Fortschritt

Stand: 2026-12-07 17:15

## Abgeschlossen
- [x] Task 1 (roderik-c1z): internal/macro removed, blank import dropped from main.go
- [x] Task 2 (roderik-tyh): macro action removed from daemon, client parser, MCP registries
- [x] Task 3 (roderik-3tp): cmd/mcp.go decoupled from internal/ai/tools, legacy MCP surface removed

## Noch offen
- [ ] Task 4 (roderik-4g5): remove REPL mode and REPL-only cobra wrappers
- [ ] Task 5 (roderik-h2m): remove AI mode and internal/ai
- [ ] Task 6 (roderik-k52): remove orphaned legacy helpers in cmd
- [ ] Task 7 (roderik-529): remove legacy root subcommands netlog, capture, httpd, state
- [ ] Task 8 (roderik-c4y): shrink cmd/root.go to minimal cobra container
- [ ] Task 9 (roderik-76m): clean go.mod/go.sum, verify windows cross build
- [ ] Task 10 (roderik-wor): clean AI/REPL/macro docs, update AGENTS.md and README.md

## Build-Status
- `go build ./...` - PASS (after Task 1)
- `go vet ./...` - PASS (after Task 1)
- `go test ./...` - not run (user directive)

## Naechster Task: roderik-4g5 (Task 4)

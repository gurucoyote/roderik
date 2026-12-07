# Entschlackungsplan: Roderik auf minimalen Kern reduzieren

Stand: 2026-12-07
Referenzbericht: `docs/plans/2026-12-07-entschlackung-bericht.md`
Tickets: Task 1 = roderik-c1z, Task 2 = roderik-tyh, Task 3 = roderik-3tp, Task 4 = roderik-4g5, Task 5 = roderik-h2m, Task 6 = roderik-k52, Task 7 = roderik-529, Task 8 = roderik-c4y, Task 9 = roderik-76m, Task 10 = roderik-wor

**Ziel:** AI-Modus, REPL-Modus, jede LLM-Konfiguration, goja-Makro-Engine sowie die daran hängende Legacy-MCP- und Legacy-Root-CLI-Schicht aus `/root/roderik` entfernen, ohne den Kern (`agent-client`, `agent-daemon`, `mcp-headless`, `mcp-desktop`, `mcp`, `browser/`, `duckduck/`, `yttrans`) zu beschädigen.

**Reihenfolge-Prinzip:** Blätter zuerst. Nach jedem einzelnen Task kompiliert das gesamte Modul sauber (`go build ./...` und `go vet ./...` grün).

**Hinweis für den Executor (aus `AGENTS.md`):**
- Vor Code-Änderungen Tickets via `bd create` anlegen und Reihenfolge via `bd dep add` verdrahten.
- Fortschrittsdatei neben dem Plan pflegen (`docs/plans/2026-12-07-entschlackung-progress.md`).
- Nach jedem Task lokal committen (vor dem Commit `bd export -o .beads/issues.jsonl` ausführen und mitstagen).
- Bei den Tests (die der Executor nach jedem Task zusätzlich zu `go build ./...` / `go vet ./...` fahren kann) gilt für `internal/agent/client`: `TMPDIR=/tmp`.

---

## Übersicht der Aufgaben

| Task | Thema | Gelöschte Dateien | Geänderte Dateien | ~Entfernte LOC |
|---|---|---|---|---|
| 1 | `internal/macro/` und Blank-Import in `main.go` entfernen | 3 | 1 | ~1.525 |
| 2 | Makro-Verdrahtung aus Daemon, Client-Parser und MCP entfernen | 0 | 5 | ~65 |
| 3 | `cmd/mcp.go` von `aitools` und Legacy-MCP-Tools befreien | 3 | 1 | ~860 |
| 4 | REPL-Einstieg, `cmd/repl*` und reine REPL-Cobra-Wrapper entfernen | 9 | 4 | ~1.560 |
| 5 | `cmd/ai*` und komplettes `internal/ai/` entfernen | 18 | 0 | ~4.255 |
| 6 | Verwaiste Legacy-MCP- und Legacy-Browser-Helfer in `cmd/` entfernen | 12 | 0 | ~1.750 |
| 7 | Legacy-Root-Subcommands (`netlog`, `capture`, `httpd`, `state`) entfernen | 6 | 0 | ~1.193 |
| 8 | `cmd/root.go` auf minimales `RootCmd` zurückbauen + Resthelfer löschen | 9 | 1 | ~2.825 |
| 9 | `go.mod` / `go.sum` bereinigen + Windows-Cross-Compile prüfen | 0 | 2 | ~20 |
| 10 | AI-/REPL-/Makro-Doku bereinigen, `README.md` und `AGENTS.md` anpassen | 11 | 2 | Doku |

Summe Go-Code: ca. **14.033 Zeilen** entfernt (60 Go-Dateien gelöscht).

---

## Aufgaben im Detail

### Task 1 (roderik-c1z): Paket `internal/macro` und Blank-Import in `main.go` entfernen

**Ziel:** Die goja-Makro-Engine als eigenständiges Blatt entfernen. `daemon.go` behandelt `macroHandler == nil` bereits sicher, daher bleibt der Build sofort grün.

**Dateien:**
- Bearbeiten: `main.go:8-9`
- Löschen: `internal/macro/engine.go` (850 LOC), `internal/macro/sandbox.go` (63 LOC), `internal/macro/engine_test.go` (609 LOC)

**Änderungen:**
1. In `main.go` den Kommentar und Blank-Import `_ "roderik/internal/macro"` (Zeilen 8-9) entfernen.
2. Verzeichnis `internal/macro/` vollständig entfernen.

**Prüfbefehl:**
```bash
go build ./... && go vet ./...
```

**Erwartetes Ergebnis:** Exit-Code 0, keine Ausgabe. `go list ./...` listet `roderik/internal/macro` nicht mehr auf.

**Geschätzt entfernt:** 3 Dateien gelöscht, 1 bearbeitet, ~1.525 LOC.

---

### Task 2 (roderik-tyh): Makro-Verdrahtung aus Daemon, Client-Parser und MCP-Registry entfernen

**Ziel:** Alle verbleibenden Aufruf-, Parser- und Hilfe-Stellen der `macro`-Aktion entfernen.

**Dateien:**
- Bearbeiten: `internal/agent/daemon/daemon.go:76-82,586-590,602-606,733`
- Bearbeiten: `internal/agent/client/parse.go:95-96,720-733`
- Bearbeiten: `cmd/agent_client.go:209`
- Bearbeiten: `cmd/mcp_agent_help.go:566-580`
- Bearbeiten: `cmd/mcp_agent_run.go:239-244`

**Änderungen:**
1. In `internal/agent/daemon/daemon.go`:
   - `macroHandler` und `RegisterMacroHandler` (Zeilen 76-82) entfernen.
   - `case "macro":` im `dispatchRequest`-Switch (Zeilen 586-590) entfernen.
   - `DispatchRequestUnlocked` (Zeilen 602-606) entfernen (vorher per Suche bestätigen, dass kein anderer Aufrufer existiert).
   - `"macro",` aus `SupportedActions()` (Zeile 733) entfernen.
2. In `internal/agent/client/parse.go`:
   - `case "macro":` (Zeilen 95-96) und `func parseMacro` (Zeilen 720-733) entfernen.
3. In `cmd/agent_client.go`:
   - Eintrag `{Action: "macro", ...}` (Zeile 209) aus `agentClientActionHelpRegistry()` entfernen.
4. In `cmd/mcp_agent_help.go`:
   - Eintrag `{Command: "macro", ...}` (Zeilen 566-580) aus `mcpAgentCommandRegistry()` entfernen.
5. In `cmd/mcp_agent_run.go`:
   - `case "macro":` (Zeilen 239-244) aus `runMCPAgentRunTool` entfernen.

**Prüfbefehl:**
```bash
go build ./... && go vet ./...
```

**Erwartetes Ergebnis:** Exit-Code 0, keine Ausgabe. `grep -rn '"macro"' cmd/ internal/` liefert keine Produktivtreffer mehr.

**Geschätzt entfernt:** 5 Dateien bearbeitet, ~65 LOC.

---

### Task 3 (roderik-3tp): `cmd/mcp.go` von `roderik/internal/ai/tools` und der Legacy-MCP-Oberfläche befreien

**Ziel:** Den einzigen Import von `internal/ai/tools` aus der MCP-Schicht lösen und die standardmäßig deaktivierte Legacy-Tool-Oberfläche (`RODERIK_MCP_ENABLE_LEGACY_TOOLS`) entfernen. Der minimale Command-Bus (`agent_help`, `agent_run`, `shutdown`) für `mcp-headless`, `mcp-desktop` und `mcp` bleibt unverändert funktionsfähig.

**Dateien:**
- Bearbeiten: `cmd/mcp.go`
- Löschen: `cmd/mcp_surface_test.go` (28 LOC), `cmd/mcp_loadurl_test.go` (43 LOC), `cmd/mcp_capture_test.go` (193 LOC)

**Änderungen:**
1. In `cmd/mcp.go`:
   - Import `aitools "roderik/internal/ai/tools"` (Zeile 19) entfernen.
   - Lokales Struct definieren:
     ```go
     type mcpBinaryResult struct {
         Text        string
         Binary      []byte
         ContentType string
         FilePath    string
         InlineURI   string
     }
     ```
   - `resultToMCP`, `decodeCaptureResultPayload` und `runMCPNetworkSaveTool` von `aitools.Result` auf `mcpBinaryResult` umstellen.
   - 7-Zeilen-Funktion `toFileURI` aus `cmd/capture.go:258-264` nach `cmd/mcp.go` verschieben (damit `cmd/capture.go` in Task 7 ohne Rückwirkung gelöscht werden kann; aus `cmd/capture.go` in diesem Zug entfernen, um Doppeldefinition zu vermeiden).
   - In `mcpCmd.Example` (Zeilen 72-73) den Hinweis auf `RODERIK_MCP_ENABLE_LEGACY_TOOLS=1` entfernen.
   - `LoadURLArgs`, `HTMLArgs`, `ToolSpec`, `loadURLToolEnabled`, `navigationToolsEnabled`, `mcpLegacyToolsEnabled` (Zeilen 44-50, 108-142) entfernen.
   - In `runMCPWithMode`: den `if !mcpLegacyToolsEnabled()`-Block direkt als einzigen Pfad ausführen (`registerMCPCommandBusTools`, `registerMCPShutdownTool`, `server.ServeStdio`) und den gesamten Legacy-Zweig (Zeilen 187-744) entfernen.
   - Nicht mehr genutzte Helfer `logToolTiming`, `min`, `boolArg`, `mcpHandleCaptureScreenshot`, `mcpHandleCapturePDF` (Zeilen 1134-1178) entfernen.
2. Die nur noch Legacy-MCP prüfenden Tests löschen: `cmd/mcp_surface_test.go`, `cmd/mcp_loadurl_test.go`, `cmd/mcp_capture_test.go`.

**Prüfbefehl:**
```bash
go build ./... && go vet ./...
```

**Erwartetes Ergebnis:** Exit-Code 0, keine Ausgabe. `cmd/mcp.go` importiert kein Paket aus `internal/ai/`.

**Geschätzt entfernt:** 3 Dateien gelöscht, 1 bearbeitet (+7 Zeilen aus `cmd/capture.go` verschoben), ~860 LOC.

---

### Task 4 (roderik-4g5): REPL-Einstieg, `cmd/repl*` und reine REPL-Cobra-Wrapper entfernen

**Ziel:** Den interaktiven REPL-Modus und alle Cobra-Kommandos, die ausschließlich `repl*`-Funktionen aufrufen, entfernen. Gemeinsam von `cmd/mcp_navigation.go`/`cmd/mcp_interact.go`/`cmd/root.go` genutzte Variablen (`elementList`, `currentIndex`, `navigateViaHrefFallback`, `setValueViaJS`) bleiben noch bis Task 6/8 erhalten, damit der Build grün bleibt.

**Dateien:**
- Bearbeiten: `main.go:17-22`
- Bearbeiten: `cmd/root.go:1363-1396` (`ClearCmd`, `ReloadCmd`, `ExitCmd`)
- Bearbeiten: `cmd/interact.go:13-41` (`ClickCmd`, `RClickCmd`, `TypeCmd` entfernen; `github.com/spf13/cobra`-Import entfernen)
- Bearbeiten: `cmd/navigate.go:19-50,54-168` (alle Cobra-Commands und `init()` entfernen; nur `hasCurrentElement`, `elementList`, `currentIndex` behalten)
- Löschen: `cmd/repl.go` (85 LOC), `cmd/repl_handlers.go` (936 LOC), `cmd/repl_registry.go` (78 LOC), `cmd/repl_registry_test.go` (113 LOC), `cmd/repl_test.go` (30 LOC), `cmd/a11y.go` (55 LOC), `cmd/css.go` (17 LOC), `cmd/inspect.go` (62 LOC), `cmd/set.go` (21 LOC)

**Änderungen:**
1. In `main.go` den Block `if cmd.Interactive && cmd.StdinIsTerminal() && cmd.StdoutIsTerminal() { ... }` (Zeilen 17-22) entfernen.
2. In `cmd/root.go` `ClearCmd`, `ReloadCmd`, `ExitCmd` (Zeilen 1363-1396) entfernen.
3. In `cmd/interact.go` die drei Cobra-Commands `ClickCmd`, `RClickCmd`, `TypeCmd` (Zeilen 13-41) und den `cobra`-Import entfernen.
4. In `cmd/navigate.go` alle Cobra-Commands (`ElemCmd`..`ParentCmd`), `init()` und ungenutzte Imports (`strconv`, `cobra`) entfernen; `elementList`, `currentIndex` und `hasCurrentElement` bis Task 6/8 stehen lassen.
5. Die 9 oben gelisteten REPL-Dateien löschen.

**Prüfbefehl:**
```bash
go build ./... && go vet ./...
```

**Erwartetes Ergebnis:** Exit-Code 0, keine Ausgabe. `github.com/chzyer/readline` wird nirgends mehr importiert.

**Geschätzt entfernt:** 9 Dateien gelöscht, 4 bearbeitet, ~1.560 LOC.

---

### Task 5 (roderik-h2m): AI-Modus (`cmd/ai*`) und komplettes Paket `internal/ai/` entfernen

**Ziel:** Den gesamten AI-Chat, alle AI-Tool-Handler und jede LLM-Provider-/Profil-/API-Key-Konfiguration entfernen.

**Dateien:**
- Löschen in `cmd/`:
  - `cmd/ai.go` (836 LOC)
  - `cmd/ai_handlers.go` (1.294 LOC)
  - `cmd/ai_handlers_network_test.go` (331 LOC)
  - `cmd/ai_handlers_url_test.go` (45 LOC)
  - `cmd/ai_inline_tool_test.go` (34 LOC)
- Löschen komplettes Verzeichnis `internal/ai/` (13 Dateien, 1.715 LOC):
  - `internal/ai/history/message.go`
  - `internal/ai/llm/provider.go`
  - `internal/ai/llm/openai/client.go`, `provider.go`, `types.go`
  - `internal/ai/profile/loader.go`, `loader_test.go`
  - `internal/ai/tools/dispatcher.go`, `dispatcher_test.go`, `registry.go`, `registry_test.go`, `sanitizer.go`, `sanitizer_test.go`

**Prüfbefehl:**
```bash
go build ./... && go vet ./...
```

**Erwartetes Ergebnis:** Exit-Code 0, keine Ausgabe. `go list ./...` enthält kein Paket unter `roderik/internal/ai/...`. `grep -rn "OPENAI_API_KEY\|ai-profiles" cmd/ internal/` liefert 0 Treffer.

**Geschätzt entfernt:** 18 Dateien gelöscht, ~4.255 LOC.

---

### Task 6 (roderik-k52): Verwaiste Legacy-MCP- und Legacy-Browser-Helfer in `cmd/` entfernen

**Ziel:** Alle Helferdateien löschen, die ausschließlich von `cmd/ai_handlers.go`, `cmd/repl_handlers.go` oder der Legacy-MCP-Oberfläche aufgerufen wurden.

**Dateien:**
- Löschen:
  - `cmd/mcp_inspect.go` (142 LOC), `cmd/mcp_inspect_test.go` (275 LOC)
  - `cmd/mcp_interact.go` (71 LOC), `cmd/mcp_interact_test.go` (213 LOC)
  - `cmd/mcp_navigation.go` (299 LOC), `cmd/mcp_navigation_test.go` (485 LOC)
  - `cmd/mcp_lazy_test.go` (84 LOC)
  - `cmd/interact.go` (Rest ~115 LOC)
  - `cmd/netprobe.go` (72 LOC)
  - `cmd/markdown.go` (13 LOC), `cmd/markdown_test.go` (49 LOC)

**Prüfbefehl:**
```bash
go build ./... && go vet ./...
```

**Erwartetes Ergebnis:** Exit-Code 0, keine Ausgabe. `golang.org/x/net/html/charset` und `golang.org/x/text/transform` werden nirgends mehr importiert.

**Geschätzt entfernt:** 11 Dateien gelöscht, ~1.818 LOC (inkl. Rest von `cmd/interact.go`).

---

### Task 7 (roderik-529): Legacy-Root-Subcommands (`netlog`, `capture`, `httpd`, `state`) entfernen

**Ziel:** Die verbleibenden Top-Level-Kommandos entfernen, die nur auf dem globalen `cmd/root.go`-Browser-State oder `survey/v2` aufbauen (während Daemon-Netzwerkerfassung und Daemon-Capture in `internal/agent/daemon/` und `browser/` vollständig erhalten bleiben).

**Dateien:**
- Löschen:
  - `cmd/netlog.go` (455 LOC)
  - `cmd/netlog_filenames.go` (107 LOC)
  - `cmd/capture.go` (Rest ~334 LOC)
  - `cmd/capture_test.go` (189 LOC)
  - `cmd/httpd.go` (65 LOC)
  - `cmd/state.go` (36 LOC)

**Prüfbefehl:**
```bash
go build ./... && go vet ./...
```

**Erwartetes Ergebnis:** Exit-Code 0, keine Ausgabe.

**Geschätzt entfernt:** 6 Dateien gelöscht, ~1.186 LOC.

---

### Task 8 (roderik-c4y): `cmd/root.go` auf minimales `RootCmd` zurückbauen und Resthelfer löschen

**Ziel:** Die gesamte doppelte Browser-/Profil-/Netzwerk-Verwaltung aus `cmd/root.go` sowie die zugehörigen interaktiven Profil- und Root-Helfer entfernen. `RootCmd` wird ein reiner Cobra-Container für `agent-client`, `agent-daemon`, `mcp-headless`, `mcp-desktop`, `mcp`, `duck` und `yttrans`.

**Dateien:**
- Löschen:
  - `cmd/profile_select.go` (823 LOC), `cmd/profile_select_test.go` (126 LOC), `cmd/profile_local_test.go` (36 LOC)
  - `cmd/paths.go` (36 LOC)
  - `cmd/navigate.go` (Rest ~20 LOC)
  - `cmd/query_helpers.go` (13 LOC), `cmd/query_helpers_browser_test.go` (184 LOC)
  - `cmd/root_events_test.go` (97 LOC)
  - `cmd/root_target_test.go` (50 LOC)
- Bearbeiten: `cmd/root.go` (von ~1.470 LOC auf ~45 LOC reduzieren)

**Änderungen an `cmd/root.go`:**
`cmd/root.go` enthält danach ausschließlich:
- `package cmd` + `import "github.com/spf13/cobra"`
- `var RootCmd = &cobra.Command{ Use: "roderik", Short: ..., Long: ..., Example: ... }` (ohne `Args`, `PersistentPreRun`, `Run`, `PersistentPostRun`, ohne globale Browser-/NetworkEventLog-Variablen, ohne `init()` mit den 9 Legacy-PersistentFlags).
- In `RootCmd.Long` den Satz zu `screenshot`/`pdf` entfernen, da nur noch `agent-client`, `agent-daemon`, `mcp-headless`, `mcp-desktop`, `mcp`, `duck`, `yttrans` registriert sind.

**Prüfbefehl:**
```bash
go build ./... && go vet ./...
```

**Erwartetes Ergebnis:** Exit-Code 0, keine Ausgabe. `github.com/AlecAivazis/survey/v2` und `golang.org/x/term` werden nirgends mehr importiert. `./roderik --help` zeigt nur noch die Kern-Subcommands.

**Geschätzt entfernt:** 9 Dateien gelöscht, 1 stark gekürzt, ~2.810 LOC.

---

### Task 9 (roderik-76m): `go.mod` / `go.sum` bereinigen und Cross-Compile prüfen

**Ziel:** Alle nun ungenutzten Fremd-Abhängigkeiten aus `go.mod` und `go.sum` entfernen und sowohl Linux- als auch Windows-Build verifizieren.

**Dateien:**
- Bearbeiten: `go.mod` (toten `replace github.com/metoro-io/mcp-golang => ...` in Zeile 27 entfernen, dann `go mod tidy`), `go.sum`

**Änderungen:**
1. Zeile 27 (`replace github.com/metoro-io/mcp-golang => github.com/metoro-io/mcp-golang v0.11.0`) aus `go.mod` entfernen.
2. `go mod tidy` ausführen.

**Prüfbefehl:**
```bash
go build ./... && go vet ./... && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null .
```

**Erwartetes Ergebnis:** Exit-Code 0 für alle drei Prüfungen. `go.mod` enthält weder `dop251/goja`, `chzyer/readline`, `AlecAivazis/survey`, `golang.org/x/term` noch `golang.org/x/text`.

**Geschätzt entfernt:** ~20 Zeilen in `go.mod`, entsprechende Einträge in `go.sum`.

---

### Task 10 (roderik-wor): AI-/REPL-/Makro-Dokumentation bereinigen und `README.md` / `AGENTS.md` aktualisieren

**Ziel:** Veraltete AI-/LLM-/REPL-/Makro-Dokumentation und Beispiel-Konfigurationen entfernen sowie die Einstiegsdokumente an den verschlankten Stand anpassen.

**Dateien:**
- Löschen:
  - `docs/ai-profiles.md`
  - `docs/ai-profiles.example.json`
  - `docs/ai-chat-plan.md`
  - `docs/goja-macro-engine-plan.md`
  - `docs/goja-macro-engine-phase2-plan.md`
  - `docs/goja-macro-engine-poc-plan.md`
  - `docs/goja-macro-engine-poc-task-breakdown.md`
  - `docs/plans/2026-08-10-macro-globals-phase1.md`
  - `docs/plans/2026-08-10-macro-globals-phase1-progress.md`
  - `docs/command-init-refactor-plan.md`
  - `test-mcp.sh`
- Bearbeiten:
  - `README.md`: Zeile 8 (Hinweis auf Legacy-DOM-Shell streichen), Zeile 57 (`go run ./cmd/mcp.go` -> `./roderik mcp-headless` / `./roderik.exe mcp-desktop`).
  - `AGENTS.md`: Einleitung (zwei Betriebsarten statt drei: `agent-client`/`agent-daemon` und MCP-Server `mcp-headless`/`mcp-desktop`), Layout (`cmd/repl*.go`, `internal/macro/`, `internal/ai/` streichen; `cmd/root.go`-Beschreibung auf minimalen Cobra-Einstieg anpassen), Abschnitt "Browser-Betrieb" um REPL-Hinweise (`type`, `--profile` interaktiv, `search`/`elem`/`click`-Hook) bereinigen.

**Prüfbefehl:**
```bash
go build ./... && go vet ./...
```
sowie Sichtprüfung:
```bash
grep -rn "ai-profiles\|OPENAI_API_KEY\|RODERIK_MCP_ENABLE_LEGACY_TOOLS\|RunREPL" README.md AGENTS.md cmd/ internal/
```

**Erwartetes Ergebnis:** Build und Vet Exit-Code 0; `grep` liefert 0 Treffer.

---

## Explizit NICHT Teil dieses Plans (YAGNI / spätere Entscheidung)

- `browser/` bleibt erhalten, weil `internal/agent/daemon/daemon.go` es für `capture-screenshot` und `capture-pdf` nutzt.
- `duckduck/` (`cmd/duck.go`) und `cmd/yttrans.go` bleiben erhalten, weil sowohl `agent-client` als auch MCP `agent_run` sie aktiv einbinden.
- `scripts/direct_review.py` (Python-Review-Skript gegen OpenRouter) ist kein Teil des Go-Binaries; Martin entscheidet separat, ob es im Repo bleibt.
- `examples/` ist ein eigenes Go-Modul und wird von `go build ./...` im Root nicht erfasst; bleibt unverändert.

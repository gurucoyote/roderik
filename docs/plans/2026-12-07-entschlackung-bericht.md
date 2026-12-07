# Entschlackungsbericht: Roderik auf minimalen Kern reduzieren

Stand: 2026-12-07

Nachtrag 2026-12-07: Die goja-Makro-Engine bleibt ausdrücklich im Projekt (Entscheidung Martin). Die Abschnitte 2.1 und 4 (Punkt 5, goja) sowie die Taskliste zu Makro sind damit gegenstandslos; die Commits zum Makro-Abbau wurden mit 8114f4e zurückgenommen.
Bezugspunkt: `/root/roderik` (Branch `master`, HEAD `6083e46`, Basisprüfung `go build ./...` und `go vet ./...` grün; `go test` gemäß Vorgabe nicht ausgeführt).

---

## 1. Kurzfazit und Umfang

Die Codebasis im Hauptmodul (`go.mod`, ohne separates Untermodul `examples/`) umfasst aktuell 37.501 Zeilen Go-Code (inkl. Tests, ermittelt per `wc -l`).

Der geplante Rückbau entfernt rund **14.030 Zeilen Go-Code** (~37 % des Hauptmoduls, davon über 70 % in `cmd/`: von 15.920 auf ca. 4.800 Zeilen), löscht 60+ Go-Dateien (Produktions- und Testcode), streicht 5 direkte Fremd-Abhängigkeiten aus `go.mod` (`github.com/dop251/goja`, `github.com/chzyer/readline`, `github.com/AlecAivazis/survey/v2`, `golang.org/x/term`, `golang.org/x/text`) samt dem toten `replace github.com/metoro-io/mcp-golang` (`go.mod:27`) und reduziert `cmd/root.go` von 1.505 auf ca. 45 Zeilen.

Was nach dem Rückbau als Kern bleibt:
- `agent-daemon` (`cmd/agent_daemon.go`, `internal/agent/daemon/`, `internal/agent/snapshot/`, `internal/agent/forms/`, `internal/agent/intent/`, `internal/agent/safety/`, `internal/agent/protocol/`, `internal/desktop/`, `internal/browserdriver/`, `internal/drivererr/`, `internal/markdown/`, `internal/appdirs/`, `internal/buildinfo/`, `browser/`)
- `agent-client` (`cmd/agent_client.go`, `cmd/desktop_delegate.go`, `cmd/suggest.go`, `internal/agent/client/`)
- Minimaler MCP-Modus (`cmd/mcp.go`, `cmd/mcp_runtime.go`, `cmd/mcp_agent_help.go`, `cmd/mcp_agent_run.go`, `cmd/mcp_snapshot_diff.go`) mit `mcp-headless`, `mcp-desktop` und dem Kompatibilitäts-Alias `mcp`, ausschließlich über die Command-Bus-Oberfläche (`agent_help`, `agent_run`, `shutdown`)
- Client-Only-Helfer `duck` (`cmd/duck.go`, `duckduck/`) und `yttrans` (`cmd/yttrans.go`), weil sie aktiv von `agent-client` und MCP `agent_run` genutzt werden (Details siehe Abschnitt 3).

---

## 2. Import-Analyse (Belege aus `go list` und Quelltext)

### 2.1 `roderik/internal/macro` (goja-Makro-Engine)
- **Wer importiert `roderik/internal/macro`?**
  Ausschließlich `main.go:9` per Blank-Import `_ "roderik/internal/macro"`. Kein anderes Paket im gesamten Repo importiert `internal/macro` (geprüft via `go list -f '{{.ImportPath}} | {{join .Imports ", "}}' ./...`).
- **Wie ist es trotzdem verdrahtet?**
  Über `init()` in `internal/macro/engine.go:50` -> `daemon.RegisterMacroHandler(HandleMacro)`.
  Die Gegenseite im Produktivcode liegt an genau fünf Stellen:
  1. `internal/agent/daemon/daemon.go:76-82` (`macroHandler`, `RegisterMacroHandler`), `:586-590` (`case "macro":`), `:602-606` (`DispatchRequestUnlocked` - laut Kommentar ausschließlich für Makro-Globals), `:733` (`"macro"` in `SupportedActions()`).
  2. `internal/agent/client/parse.go:95-96` (`case "macro":`) und `:720-733` (`parseMacro`).
  3. `cmd/agent_client.go:209` (`macro`-Eintrag in `agentClientActionHelpRegistry()`).
  4. `cmd/mcp_agent_help.go:566-580` (`macro`-Eintrag in `mcpAgentCommandRegistry()`).
  5. `cmd/mcp_agent_run.go:239-244` (`case "macro":`).
- **Fremd-Abhängigkeit:** `github.com/dop251/goja` wird ausschließlich von `internal/macro/engine.go:14`, `internal/macro/sandbox.go:6` und `internal/macro/engine_test.go:9` importiert. Mit `internal/macro` fällt `goja` (inkl. `dlclark/regexp2`, `go-sourcemap/sourcemap`, `google/pprof`) komplett aus `go.mod`.

### 2.2 `roderik/internal/ai/...` (AI-Modus und LLM-Konfiguration)
Unterpakete:
- `roderik/internal/ai/history` (200 LOC)
- `roderik/internal/ai/llm` (68 LOC)
- `roderik/internal/ai/llm/openai` (591 LOC)
- `roderik/internal/ai/profile` (439 LOC inkl. Tests; einzige Stelle im Code mit `ai-profiles.json`, `OPENAI_API_KEY`, `OPENAI_API_BASE`, `OPENAI_BASE_URL` - `internal/ai/profile/loader.go:57,169-187`)
- `roderik/internal/ai/tools` (617 LOC inkl. Tests)

**Wer importiert `roderik/internal/ai/...`?** (geprüft via `go list` und `search_files`)
Ausschließlich vier Dateien in `cmd/`:
1. `cmd/ai.go:18-22` (alle fünf `internal/ai/*`-Pakete; Cobra-Command `ai`/`chat`, Flags `--history-window`, `--model`/`-m`, `--print-config-path`).
2. `cmd/ai_handlers.go:22` (`aitools "roderik/internal/ai/tools"`).
3. `cmd/repl_handlers.go:18` (`roderik/internal/ai/profile`).
4. `cmd/mcp.go:19` (`aitools "roderik/internal/ai/tools"`).

**Entscheidender Befund zu `cmd/mcp.go:19`:**
Die Standard-MCP-Oberfläche (`!mcpLegacyToolsEnabled()`, `cmd/mcp.go:177-185`) ruft `aitools.Call` NICHT auf. Sie exponiert nur `agent_help`, `agent_run` und `shutdown`.
`aitools` wird in `cmd/mcp.go` nur an zwei Stellen gebraucht:
1. Im Opt-in-Legacy-Zweig `RODERIK_MCP_ENABLE_LEGACY_TOOLS=1` (`cmd/mcp.go:187-740`), der direkt `aitools.Call(...)` aufruft.
2. Als bloßes 5-Felder-Transport-Struct `aitools.Result` (`Text`, `Binary`, `ContentType`, `FilePath`, `InlineURI`) in `resultToMCP` (`cmd/mcp.go:796`), `decodeCaptureResultPayload` (`cmd/mcp.go:1008`) und `runMCPNetworkSaveTool` (`cmd/mcp.go:1083,1090`).

Durch ein lokales 5-Felder-Struct `mcpBinaryResult` in `cmd/mcp.go` und das Entfernen des Legacy-Zweigs `RODERIK_MCP_ENABLE_LEGACY_TOOLS` ist `cmd/mcp.go` vollständig von `internal/ai/tools` entkoppelt. Damit fällt das gesamte `internal/ai/`-Verzeichnis ersatzlos weg.

### 2.3 REPL-Modus und Legacy-Browser-State in `cmd/root.go`
- **Einstieg:** `main.go:17-22` ruft `cmd.RunREPL()` auf, wenn `cmd.Interactive && cmd.StdinIsTerminal() && cmd.StdoutIsTerminal()`.
- **REPL-Dateien:** `cmd/repl.go` (85 LOC, einziger Nutzer von `github.com/chzyer/readline`), `cmd/repl_handlers.go` (936 LOC), `cmd/repl_registry.go` (78 LOC), `cmd/repl_registry_test.go` (113 LOC), `cmd/repl_test.go` (30 LOC).
- **Reine REPL-Wrapper-Dateien in `cmd/`:**
  - `cmd/a11y.go` (`quaxCmd`, `markdownCmd`, `pickCmd` -> rufen `runQuax`, `replMarkdown`, `replPick`)
  - `cmd/css.go` (`ComputedStyleCmd` -> ruft `replComputedStyles`)
  - `cmd/inspect.go` (`BoxCmd`, `TextCmd`, `HtmlCmd`, `DescribeCmd`, `XPathCmd` -> rufen `repl*`)
  - `cmd/interact.go` (`ClickCmd`, `RClickCmd`, `TypeCmd` -> rufen `repl*`; Helfer `navigateViaHrefFallback`/`setValueViaJS` nur von `repl_handlers.go` und `mcp_interact.go` genutzt)
  - `cmd/navigate.go` (`ElemCmd`..`ParentCmd` -> rufen `repl*`; `elementList`/`currentIndex` nur von `root.go`, `repl_handlers.go` und `mcp_navigation.go` genutzt)
  - `cmd/set.go` (`SetCmd` -> ruft `replSet`)
- **Zentraler Befund zu `cmd/root.go` (1.505 LOC):**
  `agent-daemon`, `agent-client`, `mcp-headless` und `mcp-desktop` überspringen `RootCmd.PersistentPreRun` komplett (`cmd/root.go:978`). Sie haben ihre eigenen Cobra-Flags (`cmd/agent_daemon.go:59-63`, `cmd/agent_client.go:498-504`, `cmd/mcp.go:95-97`) und ihre eigene Browser-/Profil-/Netzwerk-Schicht in `internal/agent/daemon/` und `internal/desktop/`.
  **Alle 9 PersistentFlags an `RootCmd` (`cmd/root.go:1492-1503`)** (`-n/--net-activity`, `-i/--interactive`, `-v/--verbose`, `-k/--ignore-cert-errors`, `-s/--stealth`, `-d/--desktop`, `-l/--logfile`, `--profile`, `--profile-title`) sowie die globalen Variablen `Browser`, `Page`, `CurrentElement`, `Desktop`, `NetworkEventLog`, `PrepareBrowser`, `LoadURL`, `connectToWindowsDesktopChrome`, `registerPageEvents`, `ClearCmd`, `ReloadCmd`, `ExitCmd` werden von KEINEM bleibenden Kernpfad benutzt.

---

## 3. Grenzfälle, Zielkonflikte und Entscheidungen

Gemäß Vorgabe wird bei Zielkonflikten zugunsten des minimalen Kerns entschieden:

### 3.1 `browser/` (BEHALTEN) vs. `cmd/capture.go` (ENTFERNEN)
- **Beleg für `browser/`:** `internal/agent/daemon/daemon.go:28,55-56,1875,1936` importiert `roderik/browser` direkt für die Daemon-Aktionen `capture-screenshot` und `capture-pdf` (genutzt u. a. von MCP `agent_run` in `cmd/mcp_agent_run.go:209-212`). `browser/capture.go` (201 LOC) **muss bleiben**.
- **Zielkonflikt `cmd/capture.go` (341 LOC):** Stellt die Top-Level-CLI-Befehle `roderik screenshot` und `roderik pdf` bereit. Diese laufen jedoch NICHT über den Daemon, sondern über den alten globalen `cmd/root.go`-Browser-State (`ensurePageReady()`, `LoadURL()`, `Page` - `cmd/capture.go:63,73,128,138`). Würde `cmd/capture.go` behalten, müssten ~1.400 Zeilen Legacy-`cmd/root.go` + `cmd/profile_select.go` (823 LOC) + `survey/v2` mitgeschleppt werden.
- **Entscheidung:** `cmd/capture.go` und `cmd/capture_test.go` entfernen; die einzige noch von `cmd/mcp.go:809` benötigte 7-Zeilen-Hilfsfunktion `toFileURI` (`cmd/capture.go:258-264`) nach `cmd/mcp.go` übernehmen. Falls `screenshot`/`pdf` später direkt per CLI gebraucht werden, lassen sich `capture-screenshot`/`capture-pdf` mit ~30 Zeilen in `internal/agent/client/parse.go` sauber an den Daemon anbinden.

### 3.2 `duckduck/` + `cmd/duck.go` + `cmd/yttrans.go` (BEHALTEN, aber markiert)
- **Beleg:** `roderik/duckduck` (243 LOC Code, 124 LOC Test) wird genutzt von:
  - `cmd/duck.go:8` (`roderik duck`)
  - `cmd/agent_client.go:15,32,334` (`roderik agent-client duck`, Client-Only-Aktion)
  - `cmd/mcp_agent_run.go:227-232` und `cmd/mcp.go:844-854` (`agent_run` -> `duck`)
- Analog wird `cmd/yttrans.go` (184 LOC) von `cmd/agent_client.go:33,371` und `cmd/mcp_agent_run.go:233-238` genutzt.
- **Entscheidung:** Beide **bleiben**, weil die bleibenden Kernpfade (`agent-client` und MCP `agent_run`) sie aktiv einbinden und testen (`cmd/agent_client_clientonly_test.go`, `cmd/mcp_duck_test.go`, `cmd/mcp_yttrans_test.go`, `cmd/mcp_agent_help_test.go:108`, `cmd/mcp_agent_run_test.go:39,360`).
- **Hinweis:** Weder `duckduck/` noch `yttrans` benötigen Chrome/CDP. Sollte Martin später ein reines Browser-Binary ohne Such-/Transkript-Hilfen wollen, lassen sich beide in einem separaten Nachfolgeschritt sauber ablösen (inkl. Wegfall von `github.com/PuerkitoBio/goquery` und `golang.org/x/net`).

### 3.3 `RODERIK_MCP_ENABLE_LEGACY_TOOLS` und `roderik mcp`
- **Legacy-Tool-Oberfläche (`cmd/mcp.go:187-740`):** Opt-in über `RODERIK_MCP_ENABLE_LEGACY_TOOLS=1`, standardmäßig aus (`cmd/mcp_surface_test.go:5-10`). Hängt direkt an `aitools.Call(...)`, `cmd/ai_handlers.go`, `cmd/mcp_inspect.go`, `cmd/mcp_interact.go`, `cmd/mcp_navigation.go`.
  **Entscheidung:** Komplett entfernen. Der minimale MCP-Kern exponiert nur den Command-Bus (`agent_help`, `agent_run`, `shutdown`).
- **Kompatibilitätsbefehl `roderik mcp` (`cmd/mcp.go:53-75`):** Startet direkt `runMCPHeadless` (ca. 15 Zeilen) und ist in `AGENTS.md` ausdrücklich als Kompatibilitätsbefehl dokumentiert.
  **Entscheidung:** Behalten (lediglich Hilfetext um den Hinweis auf `RODERIK_MCP_ENABLE_LEGACY_TOOLS` kürzen).

### 3.4 `cmd/netlog.go`, `cmd/profile_select.go` und `cmd/httpd.go` (ENTFERNEN)
- `cmd/netlog.go` (455 LOC) + `cmd/netlog_filenames.go` (107 LOC): Operieren auf dem alten `cmd.activeEventLog` aus `cmd/root.go` und ziehen `survey/v2` herein (`cmd/netlog.go:14,227-231`). Der Daemon hat seine eigene vollständige Netzwerkerfassung (`internal/agent/daemon/network.go`: `network-list`, `network-save`, `network-set-logging`).
- `cmd/profile_select.go` (823 LOC): Interaktive Profilauswahl über `survey/v2` (`cmd/profile_select.go:15`) für `RootCmd.PersistentPreRun`. Der Daemon- und Desktop-Pfad nutzt stattdessen explizite `--profile`/`--profile-title`-Flags (`cmd/agent_daemon.go:61-62`, `cmd/agent_client.go:503-504`, `internal/desktop/desktop.go`).
- `cmd/httpd.go` (65 LOC): Statischer Dateiserver `roderik server` für `assets/`, von keinem Agent- oder MCP-Pfad genutzt. Streichkandidat -> im Plan enthalten.

---

## 4. Überraschende Mitwegfälle

Beim Rückbau fallen mehrere Hilfsdateien und Pakete mit weg, die auf den ersten Blick generisch wirken:
1. **`cmd/paths.go` (36 LOC):** `ensureUserDataRoot()` wird nur von `cmd/root.go:1088` (`PrepareBrowser`) und `defaultDownloadsDir()` (`cmd/paths.go:22`) genutzt; `defaultDownloadsDir()` nur von `cmd/netlog.go:163` und `cmd/ai_handlers.go`. Fällt komplett weg. **`internal/appdirs/appdirs.go` (82 LOC) bleibt hingegen**, weil `cmd/mcp.go:20`, `cmd/mcp_runtime.go:18`, `internal/agent/daemon/daemon.go:34` und `internal/agent/daemon/network.go:19` es direkt nutzen.
2. **`cmd/netprobe.go` (72 LOC):** `probeURL` und `decodeToUTF8` werden ausschließlich von `cmd/ai_handlers.go:197,212` genutzt. Mit ihm fallen die direkten Imports `golang.org/x/net/html/charset` und `golang.org/x/text/transform` aus `cmd/` weg.
3. **`cmd/markdown.go` (13 LOC) + `cmd/markdown_test.go` (49 LOC):** Dünner Wrapper `convertAXTreeToMarkdown`, nur von `cmd/repl_handlers.go:747` genutzt. Das eigentliche Paket `internal/markdown/` bleibt, weil `internal/agent/daemon/daemon.go` es für `capture-markdown` importiert.
4. **`cmd/state.go` (36 LOC) und `cmd/query_helpers.go` (13 LOC):** `withPage` und `queryElementsFunc` schützen bzw. bedienen ausschließlich die globale `cmd.Page` (REPL + Legacy-MCP). Der Daemon nutzt seine eigene `Session`-Sperre (`withSessionOpLock` in `internal/agent/daemon/daemon.go:597`).
5. **Fünf direkte `go.mod`-Abhängigkeiten:** `github.com/dop251/goja`, `github.com/chzyer/readline`, `github.com/AlecAivazis/survey/v2`, `golang.org/x/term` (nur `cmd/root.go:26`), `golang.org/x/text` (nur `cmd/netprobe.go:11`), plus der tote `replace github.com/metoro-io/mcp-golang` (`go.mod:27`).
6. **Nicht-Go-Artefakte zur Prüfung:**
   - `test-mcp.sh` (20 LOC): Spricht noch das alte Pre-Command-Bus-Protokoll (`load_url`, `get_html`) und bricht ohne Legacy-MCP.
   - `scripts/direct_review.py` (213 LOC): Eigenständiges Python-Review-Skript gegen OpenRouter (`OPENROUTER_BASE`, `--model openai/gpt-5.4`). Gehört nicht zum Go-Binary und nicht zur Roderik-Laufzeit; im Plan NICHT automatisch gelöscht, sondern zur Entscheidung durch Martin markiert.
   - `docs/`: 10 reine AI-/REPL-/Makro-Pläne und Beispiel-Configs (`docs/ai-profiles.md`, `docs/ai-profiles.example.json`, `docs/ai-chat-plan.md`, `docs/goja-macro-engine-*.md`, `docs/plans/2026-08-10-macro-globals-phase1*.md`, `docs/command-init-refactor-plan.md`).

---

## 5. Risiken und Gegenmaßnahmen

1. **Versteckte Test-Kopplungen in `cmd/`:**
   Einige Tests in `cmd/` testen heute Legacy-Code oder rufen alte Hilfsfunktionen auf (`cmd/mcp_capture_test.go` -> `mcpHandleCaptureScreenshot`, `cmd/mcp_lazy_test.go` -> `withPage`/`RootCmd.PersistentPreRun`, `cmd/root_events_test.go` -> `registerPageEvents`, `cmd/root_target_test.go` -> `validateRootTarget`). Der Plan ordnet das Löschen jeder Testdatei exakt dem Schritt zu, in dem das getestete Produktionssymbol fällt, sodass `go test ./...` (vom Executor ausgeführt) nicht an verwaisten Tests scheitert.
2. **Aufrufer von `roderik <url>` oder `roderik screenshot`/`roderik pdf`:**
   Bisherige Skripte oder Gewohnheiten, die `roderik https://...` ohne `agent-client` aufrufen, erhalten nach Task 8 die normale Cobra-Hilfe bzw. einen Unknown-Command-Fehler. `AGENTS.md` und `README.md` weisen bereits auf `agent-client` als Hauptpfad hin; in Task 10 werden veraltete Verweise bereinigt.
3. **Externe Skills/Workflows mit `macro`:**
   `cmd/mcp_agent_help.go:568` verweist auf Templates unter `~/.hermes/skills/devops/roderik-goja-automation/templates/`, und `docs/messenger-conversation-export.md:183-184` erwähnt Makro-Skripte. Falls nach dem Rückbau noch ein externer Workflow `agent-client macro` oder MCP `agent_run(macro)` aufruft, liefert Roderik künftig sauber `unknown command "macro"`. Das ist laut Zielsetzung ausdrücklich gewollt.
4. **Windows-Cross-Compile:**
   `cmd/desktop_delegate.go` und `internal/agent/client/daemon_cmd_windows.go` bleiben unberührt; trotzdem muss nach dem Rückbau (spätestens in Task 9) `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null .` geprüft werden.

---

## 6. Was nicht gelesen wurde (Transparenz)

Die folgenden Bereiche wurden nicht vollständig zeilenweise gelesen, sondern nur über `go list`-Importgraphen oder gezielte Suchen geprüft:
- `internal/agent/daemon/daemon.go` (3.751 LOC): Nur Makro-Stellen, `SupportedActions`, `DispatchRequest` und `capture-*`-Stellen gelesen. Risiko gering, da `go list` belegt, dass `daemon` weder `cmd`, `internal/ai` noch `internal/macro` importiert.
- `internal/desktop/desktop.go` (1.599 LOC), `internal/agent/snapshot/`, `internal/agent/forms/`, `internal/agent/intent/`, `internal/agent/safety/`: Nicht im Detail gelesen; gehören vollständig zum bleibenden Kern und importieren laut `go list` kein zu entfernendes Paket.
- `examples/` (separates `examples/go.mod`): Nicht gelesen und nicht Teil des Hauptmodul-Builds (`go build ./...`). Bleibt unangetastet; kann separat entschieden werden.
- `assets/` und `.beads/issues.jsonl`: Nicht gelesen; für den Go-Build irrelevant. (Der Executor muss vor Commits laut `AGENTS.md` `bd export -o .beads/issues.jsonl` laufen lassen.)
- `cmd/mcp_agent_help_test.go` (263 LOC) und `cmd/mcp_agent_run_test.go` (378 LOC): Nur per `search_files` auf `macro`, `duck`, `yttrans`, `capture_*` geprüft. Keine Makro-Assertions gefunden; der Executor verifiziert dies beim Testlauf in Task 2.

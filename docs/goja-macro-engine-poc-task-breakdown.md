# Roderik goja Macro Engine — PoC Task Breakdown

Stand: 08.08.2026
Basis: docs/goja-macro-engine-poc-plan.md + docs/goja-macro-engine-plan.md
Workflow: delegate-agent-loop (Coder → Reviewer → Git-and-Docs-Ops)

## Architektur-Übersicht (für Coder-Context)

```
agent_run(command: "macro", args: {code: "..."})
  → daemon.go: case "macro" → macro.Run(code, session)
    → goja.New() VM
    → Alle Commands als Globals registrieren (open, settle, fill_form_cdp, evaluate, snapshot, wait, sleep, log)
    → vm.RunString(code) mit Timeout-Kontext
    → Ergebnis als JSON zurück
```

Jeder goja-Global wrappt einen existierenden Handler 1:1:
```go
r.vm.Set("open", func(call goja.FunctionCall) goja.Value {
    url := call.Argument(0).String()
    req := buildRequest("open", url)
    resp := handleOpen(ctx, req, r.session, cfg)
    return responseToObject(r.vm, resp)
})
```

KEINE Duplikation der Business-Logik. Die existierenden Handler (handleOpen, handleSettle,
handleFillFormCDP, handleEvaluate, handleSnapshot, handleWait) werden per Closure aufgerufen.

## Wichtige Referenzen für Coder

- Handler-Signatur: `func handleXxx(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response`
- Session struct: daemon.go:85 — enthält Page, Browser, Refs, NetworkLog etc.
- protocol.Request: `{Version, ID, Action, Params json.RawMessage}`
- protocol.Response: `{Version, ID, Success *bool, Data json.RawMessage, Error string}`
- successResponse(id, data) / errorResponse(id, err) — Helper in daemon.go
- Daemon-Config: `cfg Desktop bool` — Desktop-Mode-Flag für reboundDesktopPage
- Alle Commands die mit der Seite interagieren brauchen `ensurePage(ctx, session, cfg)`
- PoC: NUR headless — kein Desktop, kein MCP (kommt in Phase 2)

## Goja-spezifische Hinweise

- `github.com/dop251/goja` — pure Go, kein cgo
- `goja.New()` erzeugt Runtime, `vm.RunString(code)` führt aus
- `vm.Set("name", func(call goja.FunctionCall) goja.Value { ... })` registriert Globals
- `vm.ToValue(goValue)` konvertiert Go→goja (nur map[string]any und []any, keine Structs!)
- `vm.Interrupt(reason)` bricht Ausführung ab (für Timeout)
- `call.Argument(0).String()` / `.ToInteger()` / `.Export()` für Parameter
- ES5.1 + ES6 (arrow functions, template strings, Map, Set, Promise NICHT)

---

## Story 1: Core Engine — goja VM + Globals

### Ziele
- `internal/macro/engine.go` — Runner, Run(), Command-Registrierung (~150 Zeilen)
- `internal/macro/sandbox.go` — Timeout, Memory-Limit, verbotene Globals (~40 Zeilen)
- `go.mod` — `require github.com/dop251/goja`
- `go build ./...` kompiliert

### engine.go — API-Design

```go
package macro

type Runner struct {
    session *daemon.Session  // existierende Daemon-Session
    cfg     daemon.Config
    timeout time.Duration    // default 60s
}

func NewRunner(session *daemon.Session, cfg daemon.Config) *Runner
func (r *Runner) Run(code string) (map[string]any, error)
```

Run() intern:
1. Context mit Timeout erzeugen
2. `vm := createVM()` → goja.Runtime mit sandbox (eval/Function/setTimeout/setInterval=undefined)
3. `r.registerGlobals(ctx, vm)` → 8 Globals registrieren
4. Timeout-Goroutine starten (vm.Interrupt nach Timeout)
5. `val, err := vm.RunString(code)`
6. Ergebnis per `exportValue(val)` → map[string]any

### MVP Globals (8 Stück)

| Global | Handler | Params |
|--------|---------|--------|
| `open(url)` | handleOpen | url string |
| `settle(ms)` | handleSettle | ms int (optional, default 5000) |
| `fill_form_cdp(values)` | handleFillFormCDP | values object |
| `evaluate(code)` | handleEvaluate | code string |
| `snapshot()` | handleSnapshot | keine |
| `wait(selector, ms)` | handleWait | selector string, ms int (optional) |
| `sleep(ms)` | time.Sleep | ms int |
| `log(msg)` | log.Printf | msg string |

### Wrapper-Pattern (für jeden Global)

```go
r.vm.Set("open", func(call goja.FunctionCall) goja.Value {
    url := call.Argument(0).String()
    params, _ := json.Marshal(map[string]any{"url": url})
    req := protocol.Request{Version: 1, ID: "macro-open", Action: "open", Params: params}
    resp := daemon.HandleOpen(ctx, req, r.session, r.cfg)
    return responseToObject(r.vm, resp)
})
```

ABER: Die Handler sind package-private (handleOpen, nicht HandleOpen). Lösung:
- Entweder: Die Globals werden im daemon-Package registriert (nicht in macro/)
- Oder: Export-Wrapper im daemon-Package, die macro/ aufruft

BESSER (weniger invasive): Ein function-registry-Pattern. Der Runner kriegt eine Map von
Action-Name → Handler-Funktion. Daemon dispatcht per Reflection oder direkter Map.

NOCH BESSER (einfachster PoC): Die Globals wrappen dispatchRequest() direkt:
```go
r.vm.Set("open", func(call goja.FunctionCall) goja.Value {
    url := call.Argument(0).String()
    params, _ := json.Marshal(map[string]any{"url": url})
    req := protocol.Request{Version: 1, ID: "macro-open", Action: "open", Params: params}
    resp := daemon.DispatchRequest(ctx, r.session, r.cfg, req)
    return responseToObject(r.vm, resp)
})
```

DispatchRequest ist bereits exported (daemon.go:524)! Das ist der einfachste Weg:
Jeder Global ruft DispatchRequest mit dem passenden Action-Namen. Keine neuen Exports nötig.

### sandbox.go

- `createVM() *goja.Runtime` — erzeugt VM ohne fs/net/process
- `eval`, `Function`, `setTimeout`, `setInterval` → undefined
- Timeout per Context + Goroutine: `vm.Interrupt("macro timeout")`
- `exportValue(val goja.Value) map[string]any` — exportiert goja-Value nach Go-Map

### Abhängigkeiten zu bestehenden Packages

- `roderik/internal/agent/daemon` — DispatchRequest, Session, Config
- `roderik/internal/agent/protocol` — Request, Response
- `github.com/dop251/goja`

### Test-Kommando

```
cd /root/roderik && GOCACHE=/root/roderik/.cache go build ./...
```

---

## Story 2: Daemon Integration

### Ziele
- `case "macro"` im dispatch switch (daemon.go ~519)
- `handleMacro(ctx, req, session, cfg)` — ruft macro.Run()
- `daemonSupportedActions()` um "macro" ergänzen

### handleMacro

```go
func handleMacro(ctx context.Context, req protocol.Request, session *Session, cfg Config) protocol.Response {
    var params struct {
        Code string `json:"code"`
    }
    if err := json.Unmarshal(req.Params, &params); err != nil {
        return errorResponse(req.ID, fmt.Errorf("macro: %w", err))
    }
    runner := macro.NewRunner(session, cfg)
    result, err := runner.Run(params.Code)
    if err != nil {
        return errorResponse(req.ID, fmt.Errorf("macro: %w", err))
    }
    data, _ := json.Marshal(result)
    return successResponse(req.ID, data)
}
```

### daemonSupportedActions()

Am Ende der Liste (Zeile ~600) `"macro"` hinzufügen.

### Import

`"roderik/internal/macro"` im daemon.go Import-Block.

---

## Story 3: CLI Surface

### Ziele
- `parse.go`: `case "macro"` → `parseMacro(args)` mit --code, --template, --params Flags
- `agent_client.go`: `agentClientActionHelpRegistry()` um macro-Eintrag ergänzen
- `mcp_agent_help.go`: macro Command-Registry-Eintrag (für spätere MCP-Nutzung)
- `mcp_agent_run.go`: `case "macro"` dispatch (für spätere MCP-Nutzung)

### parseMacro (in parse.go)

```go
func parseMacro(args []string) (ParsedCommand, error) {
    fs := flag.NewFlagSet("macro", flag.ContinueOnError)
    code := fs.String("code", "", "JavaScript macro code")
    template := fs.String("template", "", "Template name from skill")
    params := fs.String("params", "", "Template parameters as JSON")
    if err := fs.Parse(args); err != nil {
        return ParsedCommand{}, err
    }
    return ParsedCommand{
        Action: "macro",
        Params: map[string]any{
            "code":     *code,
            "template": *template,
            "params":   *params,
        },
    }, nil
}
```

### MCP Registry (mcp_agent_help.go)

```go
{
    Command:      "macro",
    Summary:      "Execute JavaScript macro in goja sandbox with Roderik commands as globals",
    Execution:    "daemon",
    DaemonAction: "macro",
    Params: map[string]any{
        "code": map[string]any{"type": "string", "required": true},
    },
    Examples: []string{
        `{"command":"macro","args":{"code":"open('https://example.com'); return snapshot();"}}`,
    },
},
```

### MCP Run (mcp_agent_run.go)

```go
case "macro":
    text, err := runMCPJSONDaemonTool(ctx, runtime, "macro", args)
    if err != nil {
        return nil, err
    }
    return mcp.NewToolResultText(text), nil
```

---

## Story 4: Tests

### engine_test.go

1. **TestRunEmptyCode** — vm.RunString("") → error
2. **TestRunReturnValue** — `return {status: "ok"}` → map mit status:ok
3. **TestRunSleep** — `sleep(100); return {slept: true}` → verifiziert dass es ≈100ms dauert
4. **TestRunLog** — `log("hello"); return {logged: true}` → verifiziert dass kein Fehler
5. **TestRunTimeout** — Endlosschleife → Timeout-Error
6. **TestSandboxNoEval** — `eval("1+1")` → error (eval ist undefined)
7. **TestSandboxNoFunction** — `new Function("return 1")` → error
8. **TestExportValue** — verschiedene goja-Typen → korrekte Go-Repräsentation

### Test-Helfer: MockSession

Für Tests die keinen echten Browser brauchen: Die Handler werden nicht aufgerufen,
nur die VM-Logik getestet. Für Integrationstests (mit Browser) wird Story 5 genutzt.

---

## Story 5: Skill + bahn.de-Template + Integrationstest

### Ziele
- Skill `roderik-goja-automation` unter ~/.hermes/skills/devops/
- Template `templates/bahn-de-search.js` mit {{PLACEHOLDER}}n
- SKILL.md mit API-Referenz und Template-Dokumentation
- Integrationstest: bahn.de-Suche per macro --code (headless)

### Skill-Struktur

```
~/.hermes/skills/devops/roderik-goja-automation/
  SKILL.md
  templates/
    bahn-de-search.js
```

### Template (bahn-de-search.js)

Platzhalter: {{START}}, {{ZIEL}}, {{DATUM}}, {{ZEIT}}, {{ANKUNFT_ODER_ABFAHRT}}

Flow:
1. open("https://www.bahn.de/buchung/start") 
2. settle(5000)
3. fill_form_cdp({"Start": "{{START}}", "Ziel": "{{ZIEL}}"})
4. evaluate(...) — Datum+Zeit setzen
5. evaluate(...) — Submit-Button klicken
6. settle(3000)
7. evaluate("document.body.innerText") → Ergebnisse scrapen
8. return {status: "ok", results: text.substring(0, 2000)}

### Integrationstest

```bash
# Template mit Werten füllen und per agent-client ausführen
CLI="/root/roderik/roderik_linux agent-client --session mcp-headless"
CODE=$(sed -e 's/{{START}}/Vöhringen/g' ...)
$CLI macro --code "$CODE"
# Erwartet: JSON mit status:ok und Verbindungsdaten
```

---

## Implementierungsreihenfolge

Stories 1-3 können teilweise parallel laufen, aber die Abhängigkeiten sind:

1. **Story 1 (Core Engine)** — KEINE Abhängigkeiten, zuerst
2. **Story 2 (Daemon)** — hängt von Story 1 ab (braucht macro-Package)
3. **Story 3 (CLI)** — hängt von Story 1 ab (braucht macro-Package), kann parallel zu Story 2
4. **Story 4 (Tests)** — hängt von Story 1 ab, kann parallel zu 2+3
5. **Story 5 (Skill+Template)** — hängt von allen 1-4 ab

## Delegation-Kontext pro Story

### Story 1 Context

```
WORKDIR: /root/roderik — run ALL commands from this directory

NEUE DATEIEN:
- internal/macro/engine.go (~150 Zeilen)
- internal/macro/sandbox.go (~40 Zeilen)
- go.mod (nur Zeile mit goja hinzufügen, NICHT go mod tidy — kein Netzwerk)

BESTEHENDE DATEIEN:
- internal/agent/daemon/daemon.go — Session struct (Zeile 85-100), DispatchRequest (Zeile 524)
- internal/agent/daemon/daemon.go — Config struct (Desktop, LogFile, BrowserBin etc.)
- internal/agent/protocol/protocol.go — Request/Response structs

HANDLER-SIGNATUREN (die du wrappen musst):
- DispatchRequest(ctx, session, cfg, req) protocol.Response — EXPORTED (Zeile 524)
- handleOpen(ctx, req, session, cfg) protocol.Response — UNEXPORTED (Zeile 985)
- handleSettle(ctx, req, session, cfg) protocol.Response — UNEXPORTED (Zeile 2100)
- handleFillFormCDP(ctx, req, session, cfg) protocol.Response — UNEXPORTED (Zeile 2268)
- handleEvaluate(ctx, req, session, cfg) protocol.Response — UNEXPORTED (Zeile 1820)
- handleSnapshot(ctx, req, session, cfg) protocol.Response — UNEXPORTED (Zeile 626)
- handleWait(ctx, req, session, cfg) protocol.Response — UNEXPORTED (Zeile 2780)

WICHTIG: Die Handler sind UNEXPORTED (kleingeschrieben). Verwende DispatchRequest()
statt die Handler direkt aufzurufen — DispatchRequest ist exported und dispatcht
anhand des Action-Strings an den richtigen Handler.

PARAMS-FORMAT pro Action (für DispatchRequest):
- open: {"url": "https://..."}
- settle: {"timeout": 5000}
- fill_form_cdp: {"values": {"field": "value"}}
- evaluate: {"code": "js code"}
- snapshot: {} (leer)
- wait: {"selector": "css", "timeout": 10000}

GOJA-WICHTIG:
- vm.Set("open", func(call goja.FunctionCall) goja.Value { ... })
- call.Argument(0).String() für Strings, .ToInteger() für Zahlen
- Nur map[string]any und []any als Rückgabetypen, KEINE Structs
- vm.ToValue(goMap) für Go→goja-Konvertierung
- responseToObject: bei resp.Error != "" → goja-Exception werfen (vm.NewGoError)
  bei resp.Success → Data als map[string]any parsen und zurückgeben

SANDBOX:
- vm.Set("eval", goja.Undefined())
- vm.Set("Function", goja.Undefined())  
- vm.Set("setTimeout", goja.Undefined())
- vm.Set("setInterval", goja.Undefined())

TIMEOUT: 60s default. Context.WithTimeout + Goroutine die vm.Interrupt("macro timeout") aufruft.

TEST COMMAND: cd /root/roderik && GOCACHE=/root/roderik/.cache go build ./...
```

### Story 2 Context

```
WORKDIR: /root/roderik — run ALL commands from this directory

BESTEHENDE DATEIEN:
- internal/agent/daemon/daemon.go — dispatch switch ab Zeile 495-521
- internal/agent/daemon/daemon.go — daemonSupportedActions() ~Zeile 586-607
- internal/macro/engine.go — Runner, NewRunner(), Run() (von Story 1)

ZU ÄNDERN:
1. daemon.go imports: "roderik/internal/macro" hinzufügen
2. dispatch switch (vor "default:" bei Zeile 519):
   case "macro":
       return handleMacro(ctx, req, session, cfg)
3. Neue Funktion handleMacro (irgendwo nach den existierenden Handlern):
   - Params struct mit Code string `json:"code"`
   - json.Unmarshal(req.Params, &params)
   - runner := macro.NewRunner(session, cfg)
   - result, err := runner.Run(params.Code)
   - Bei Error: errorResponse, sonst json.Marshal(result) + successResponse
4. daemonSupportedActions(): "macro" in die Liste (alphabetisch passt es nach "get")

PITFALL: Der Import-Block hat stdlib und lokale Imports. Füge "roderik/internal/macro"
in den lokalen Block ein.

TEST COMMAND: cd /root/roderik && GOCACHE=/root/roderik/.cache go build ./...
```

### Story 3 Context

```
WORKDIR: /root/roderik — run ALL commands from this directory

BESTEHENDE DATEIEN:
- internal/agent/client/parse.go — ParseCommand switch (Zeile 19-98)
- cmd/agent_client.go — agentClientActionHelpRegistry() (Zeile 175-208)
- cmd/mcp_agent_help.go — mcpAgentCommandRegistry() (ab Zeile 20)
- cmd/mcp_agent_run.go — runMCPAgentRunTool switch (ab Zeile ~100)

ZU ÄNDERN:

1. parse.go: case "macro": return parseMacro(args[1:])
   Neue parseMacro Funktion (nach parseSettle/parseFillFormCDP):
   - --code flag: JavaScript-Code
   - --template flag: Template-Name (optional)  
   - --params flag: JSON-Parameter-String (optional)
   - Gibt ParsedCommand{Action: "macro", Params: map[string]any{...}}

2. agent_client.go: neuen Eintrag in registry:
   {Action: "macro", Summary: "Execute JavaScript macro in goja sandbox",
    Examples: []string{`roderik agent-client macro --code "open('https://example.com'); return snapshot();"`}}

3. mcp_agent_help.go: neuen Command-Eintrag:
   Command: "macro", DaemonAction: "macro", Execution: "daemon"

4. mcp_agent_run.go: case "macro": → runMCPJSONDaemonTool(ctx, runtime, "macro", args)

PITFALL: Command-Feld in Registry ist underscore ("macro"), DaemonAction ist kebab ("macro").
Hier sind beide gleich, aber trotzdem korrekt setzen.

TEST COMMAND: cd /root/roderik && GOCACHE=/root/roderik/.cache go build ./...
```

### Story 4 Context

```
WORKDIR: /root/roderik — run ALL commands from this directory

NEUE DATEI: internal/macro/engine_test.go (~120 Zeilen)

BESTEHENDE DATEIEN:
- internal/macro/engine.go — NewRunner, Run()
- internal/macro/sandbox.go — createVM, exportValue
- internal/agent/daemon/daemon.go — Session struct

TESTS (8 Stück):
1. TestRunEmptyCode — erwartet Error
2. TestRunReturnValue — "return {status: 'ok'}" → map mit status:ok
3. TestRunSleep — "sleep(100); return {slept: true}" → Dauer prüfen
4. TestRunLog — "log('hello'); return {} → kein Fehler
5. TestRunTimeout — Endlosschleife → Timeout-Error nach ~2s (niedriger Timeout im Test)
6. TestSandboxNoEval — "eval('1+1')" → Error (eval undefined)
7. TestSandboxNoFunction — "new Function('return 1')" → Error
8. TestExportValue — String, Number, Object, Array → korrekt

TEST SESSION: Du brauchst eine minimale Session. DispatchRequest wird NICHT
aufgerufen in diesen Tests — die Globals sind im Test nicht registriert.
Teste NUR die VM-Logik, nicht die Handler-Wrapper.

TIMEOUT IM TEST: Setze timeout auf 2s statt 60s für den Timeout-Test.

TEST COMMAND: cd /root/roderik && GOCACHE=/root/roderik/.cache go test ./internal/macro/ -v
```

---

## Geschätzte Aufwände

| Story | Was | Aufwand | Abhängigkeiten |
|-------|-----|---------|---------------|
| 1 | Core Engine | 2h | keine |
| 2 | Daemon Integration | 30min | Story 1 |
| 3 | CLI Surface | 45min | Story 1 |
| 4 | Tests | 1h | Story 1 |
| 5 | Skill + Template | 1h | Story 1-4 |
| **Total** | | **~5h** | |

---

## Definition of Done (PoC)

- [ ] `GOCACHE=/root/roderik/.cache go build ./...` kompiliert
- [ ] `GOCACHE=/root/roderik/.cache go test ./internal/macro/ -v` besteht
- [ ] `roderik_linux agent-client macro --help` zeigt Syntax
- [ ] `roderik_linux agent-client macro --code "open('https://example.com'); return {title: 'test'};"` funktioniert (headless)
- [ ] Bahn.de-Template aus Skill ladbar und ausführbar
- [ ] Skill im Git committed
- [ ] Keine Regression: `GOCACHE=/root/roderik/.cache go test ./...` besteht

---

## Risiken & Fallbacks

1. **DispatchRequest statt direkter Handler**: DispatchRequest dispatched anhand
   des Action-Strings. Das funktioniert für alle Commands, aber der Overhead
   (JSON-Marshalling) ist höher. Akzeptabel für PoC, in Phase 2 auf direkte
   Handler umstellen.

2. **Kein go mod tidy**: Wir haben keinen Netzwerkzugriff. `go get github.com/dop251/goja`
   und `go mod tidy` funktionieren nicht. Stattdessen: goja manuell in go.mod
   eintragen und das Module-Cache-Problem dokumentieren. ODER: prüfen ob goja
   bereits im GOMODCACHE liegt.

3. **Template-Code-Qualität**: Explorer-Agent schreibt JS, das nicht immer
   idiomatisch ist. Lösung: Coder-Review vor Commit.

4. **Timeout bei bahn.de**: Headless-Browser braucht für bahn.de manchmal >60s.
   Lösung: Timeout im Macro auf 90s erhöhen oder Template mit kürzeren Settle-Zeiten.
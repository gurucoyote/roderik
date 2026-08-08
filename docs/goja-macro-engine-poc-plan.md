# Roderik goja Macro Engine — Proof of Concept Implementierungsplan

Stand: 08.08.2026
Status: Entwurf

## PoC-Ziel

Minimale lauffähige Makro-Engine mit EINEM realen Workflow (bahn.de-Suche),
der beweist, dass das Makro-Pattern Token-Roundtrips eliminiert und
Fehlerbehandlung lokalisiert. Templates leben in einem Skill, werden von
einem Explorer-Agent entworfen, von einem Coder implementiert und vom
LLM zur Laufzeit parametrisiert.

## Abgrenzung: Was der PoC ist und was nicht

**IST:**
- goja-VM mit 5-6 Commands (open, settle, fill_form_cdp, evaluate, snapshot, wait)
- Template-Loading aus Skill (skill_view → JS-Code mit Placeholdern → String-Ersetzung)
- Ein getestetes bahn.de-Template
- Daemon-Dispatch: neuer `macro` Command
- CLI: `agent-client macro --code "..."` und `agent-client macro --template bahn-de-search --params '{"start":"Vöhringen","ziel":"Nürnberg Hbf"}'`
- Integrationstest gegen bahn.de (headless)

**IST NICHT:**
- Phase 2/3 Features (nested macros, retry, assert, template library)
- MCP-Tool (nur CLI im PoC)
- lait-Integration
- Performance-Benchmarks

## Architektur

```
┌─────────────────────────────────────────────────────┐
│ LLM                                                  │
│  skill_view('roderik-goja-automation',               │
│    'templates/bahn-de-search.js')                    │
│  → erhält Template-JS mit {{PLACEHOLDER}}n           │
│  → substituiert mit konkreten Werten                 │
│  → agent_run(command: "macro", code: "...")          │
└────────────────────┬────────────────────────────────┘
                     │
┌────────────────────▼────────────────────────────────┐
│ daemon.go: case "macro"                              │
│  → macro.Run(code, session)                          │
└────────────────────┬────────────────────────────────┘
                     │
┌────────────────────▼────────────────────────────────┐
│ internal/macro/engine.go                             │
│  goja VM                                             │
│  Globals: open, settle, fill_form_cdp, evaluate,     │
│           snapshot, wait, log, sleep                 │
│  Jeder Global ruft existierenden Handler (z.B.       │
│  handleFillFormCDP) synchron auf                     │
│  → Ergebnis-JSON zurück an Daemon → LLM              │
└─────────────────────────────────────────────────────┘
```

## Neue Dateien

```
internal/macro/
  engine.go        — goja Runtime, Run(), Command-Registrierung (~120 Zeilen)
  engine_test.go   — Unit-Tests mit Mock-Session (~80 Zeilen)
  sandbox.go       — Timeout, verbotene Globals (~30 Zeilen)
```

## Änderungen an bestehenden Dateien

| Datei | Änderung | ~Zeilen |
|---|---|---|
| `daemon.go` | `case "macro"` im dispatch switch (neben Zeile 514) | +10 |
| `cmd/agent_client.go` | `parseMacro()` + Hilfe-Eintrag | +25 |
| `cmd/mcp_agent_help.go` | `macro` Command-Registry-Eintrag | +15 |
| `cmd/mcp_agent_run.go` | `case "macro"` dispatch | +8 |
| `go.mod` | `require github.com/dop251/goja` | +1 |

## Skill: roderik-goja-automation

```
~/.hermes/skills/devops/roderik-goja-automation/
  SKILL.md                          — Skill-Doku, Trigger, API-Referenz
  templates/
    bahn-de-search.js               — Bahn.de-Verbindungssuche (MVP-Template)
    interrail-pass-search.js        — Interrail-Pass-Suche (Template)
```

## Template-Format

```javascript
// templates/bahn-de-search.js
// Platzhalter: {{START}}, {{ZIEL}}, {{DATUM}}, {{ZEIT}}, {{ANKUNFT_ODER_ABFAHRT}}

try {
    // Seite laden + SPA-Rendering abwarten
    open("https://www.bahn.de/buchung/start");
    settle(5000);

    // Start + Ziel per CDP (trusted, akzeptiert von µWeb)
    var fillResult = fill_form_cdp({
        "Start": "{{START}}",
        "Ziel": "{{ZIEL}}"
    });
    log("fill-form-cdp: " + JSON.stringify(fillResult));

    // Wenn was geskipped wurde: Fallback per evaluate
    if (fillResult.skipped && fillResult.skipped.length > 0) {
        for (var i = 0; i < fillResult.skipped.length; i++) {
            var key = fillResult.skipped[i];
            log("Feld '" + key + "' geskipped, versuche evaluate-Fallback");
            // Fallback-Logik hier
        }
    }

    // Datum + Uhrzeit per evaluate setzen
    evaluate('(function(){...})()');  // siehe bahn-de-automation-plan.md

    // Suchen-Button klicken
    evaluate('(function(){...})()');

    // Ergebnisse abwarten
    settle(3000);

    // Text scrapen
    var text = evaluate('document.body.innerText');
    return { status: "ok", results: text.substring(0, 2000) };

} catch (e) {
    return { status: "error", message: e.message || String(e) };
}
```

**Wichtig**: Das Template wird NIE roh ausgeführt. Das LLM lädt es per
`skill_view(name, 'templates/bahn-de-search.js')`, ersetzt die
`{{PLACEHOLDER}}` mit konkreten Werten, und schickt das Ergebnis als
`macro --code`.

## Explorer-Agent-Workflow

Der Explorer-Agent erstellt Templates in drei Phasen:

### Phase A: Exploration (manuell oder semi-automatisch)

1. Explorer-Agent führt einen Workflow als sequentielle Commands aus
   (z.B. bahn.de-Suche mit 15 agent_run-Calls)
2. Zeichnet die Command-Sequenz auf (action + params + result)
3. Identifiziert: Welche Parameter variieren? Welche Schritte sind
   deterministisch? Wo gibt es Fallback-Logik?

### Phase B: Codierung

1. Explorer-Agent schreibt JS-Template mit Platzhaltern
2. Baut Fallback-Logik für bekannte Fehlerfälle ein
   (z.B. "wenn fill-form-cdp skipped, versuche evaluate")
3. Schreibt das Template per skill_manage in den Skill
4. Dokumentiert Platzhalter und erwartete Input-Typen in SKILL.md

### Phase C: Verifikation

1. Coder-Agent (delegiert) testet das Template gegen die Live-Seite
2. Mindestens 3 Runs mit unterschiedlichen Parametern
3. Bei Fehlern: zurück zu Phase B (Template reparieren)
4. Bei Erfolg: Template als "verified" markieren

## MVP-Commands (minimaler Satz für PoC)

| goja Global | Go-Handler | Prio |
|---|---|---|
| `open(url)` | handleOpen | P0 |
| `settle(ms?)` | handleSettle | P0 |
| `fill_form_cdp(values)` | handleFillFormCDP | P0 |
| `evaluate(code)` | handleEvaluate | P0 |
| `snapshot()` | handleSnapshot | P1 |
| `wait(selector, ms?)` | handleWait | P1 |
| `sleep(ms)` | time.Sleep (Utility) | P0 |
| `log(msg)` | log.Printf (Utility) | P0 |

## engine.go — Kern-Design

```go
package macro

import (
    "context"
    "fmt"
    "time"
    "github.com/dop251/goja"
)

type Runner struct {
    session *Session       // existierende Daemon-Session
    timeout time.Duration  // default 30s
    vm      *goja.Runtime
}

func NewRunner(session *Session) *Runner { ... }

func (r *Runner) Run(code string) (map[string]any, error) {
    ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
    defer cancel()

    r.vm = createVM()
    r.registerGlobals(ctx)

    val, err := r.vm.RunString(code)
    if err != nil {
        return nil, fmt.Errorf("macro: %w", err)
    }
    // goja-Value → map[string]any exportieren
    return exportValue(val), nil
}
```

Jeder Global (z.B. `open`) ist ein Closure, das den existierenden Handler
aufruft und das Ergebnis als goja-Object zurückgibt:

```go
r.vm.Set("open", func(call goja.FunctionCall) goja.Value {
    url := call.Argument(0).String()
    // existierenden handleOpen aufrufen
    resp := handleOpen(ctx, buildRequest("open", url), r.session, cfg)
    // Response → goja Object
    return responseToObject(r.vm, resp)
})
```

**Pattern**: Die Globals wrappen die existierenden Handler 1:1. Keine
Duplikation der Business-Logik. Die Handler bekommen einen Request gebaut,
führen ihre existierende Logik aus (inkl. reboundDesktopPage, Fehlerbehandlung),
und das Ergebnis wird ins goja-Objekt gemappt.

## Integrationstest

```bash
# 1. Daemon starten (headless)
pkill roderik_linux; sleep 1
rm -f /root/.config/roderik/agent/mcp-headless.sock
/root/roderik/roderik_linux agent-daemon --session mcp-headless 2>/tmp/roderik.log &
sleep 5

# 2. Template mit Werten ausführen
CLI="/root/roderik/roderik_linux agent-client --session mcp-headless"
CODE=$(sed -e 's/{{START}}/Vöhringen/g' \
          -e 's/{{ZIEL}}/Nürnberg Hbf/g' \
          -e 's/{{DATUM}}/12.07.2026/g' \
          -e 's/{{ZEIT}}/20:00/g' \
          -e "s/{{ANKUNFT_ODER_ABFAHRT}}/Ankunft/g" \
          ~/.hermes/skills/devops/roderik-goja-automation/templates/bahn-de-search.js)
$CLI macro --code "$CODE"

# 3. Erwartet: JSON mit status:"ok" und Verbindungsdaten (nicht null/leer)
```

## Geschätzte Aufwände

| Komponente | Aufwand | Wer |
|---|---|---|
| `internal/macro/engine.go` | 2h | Coder (delegated) |
| `internal/macro/sandbox.go` | 30min | Coder |
| `internal/macro/engine_test.go` | 1h | Coder |
| Daemon-Dispatch | 15min | Coder |
| CLI-Parsing | 30min | Coder |
| go.mod + go.sum | 5min | Coder |
| `roderik-goja-automation` Skill | 45min | Explorer + Coder |
| Bahn.de-Template schreiben | 1h | Explorer-Agent (sequentiell → Template) |
| Integrationstest | 30min | Reviewer |
| **Total** | **~6h** | |

## Definition of Done (PoC)

- [ ] `go build ./...` kompiliert
- [ ] `go test ./internal/macro/ -v` besteht
- [ ] `agent-client macro --help` zeigt Syntax
- [ ] `agent-client macro --code "open('https://example.com'); return get();"` funktioniert
- [ ] Bahn.de-Template aus Skill lädt und findet Verbindungen
- [ ] Template in Skill committed
- [ ] `roderik-goja-automation` Skill dokumentiert API und Templates

## Risiken

1. **goja ↔ Go-Type-Mapping**: goja's `Runtime.ToValue()` für komplexe
   Go-Typen kann überraschen. Lösung: nur map[string]any und []any als
   Rückgabetypen, kein Marshalling von Structs in goja.

2. **Handler-Signaturen**: Die existierenden Handler erwarten
   `protocol.Request` + `protocol.Response`. Wrappen ist möglich, aber
   manche Handler brauchen `ensurePage()` das Seiteneffekte hat.
   Lösung: Alle Globals rufen `ensurePage` vor der ersten Aktion.

3. **Timeout-Probleme**: Makro läuft 30s, aber bahn.de braucht manchmal
   länger (erstes open bis 90s im Desktop-Mode). Lösung: Timeout
   konfigurierbar, default 60s für PoC.

4. **Template-Code-Qualität**: Explorer-Agent schreibt JS, das nicht
   immer idiomatisch ist. Lösung: Coder-Review vor Commit ins Skill-Repo.
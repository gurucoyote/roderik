# Roderik goja Macro Engine — Implementierungsplan

Stand: 30.07.2026
Inspiriert von: AIMyAPI (QuickJS-Sandbox-Pattern), Runline (204-Plugin-Architektur)

_Eine Plandatei aus der Bauzeit. Die Umsetzung nennt die Navigationsfunktion `open(url)` statt `load_url`; die Engine ist seit Dezember 2026 ausdrücklich Teil des Kerns._

## Motivation

Heute steuern LLMs Roderik per Command-Bus: JEDE Aktion ist ein separater
`agent_run`-Call mit Roundtrip (LLM→MCP→Daemon→Browser→Daemon→MCP→LLM).
Komplexe Automation (bahn.de-Buchung, Messenger-Extraktion, Formular-Strecken)
braucht 15-20 einzelne Commands.

Das LLM muss bei jedem Schritt:
- Den DOM-State aus der Ferne interpretieren
- Den nächsten Command planen
- Mit Ref-Invalidation durch DOM-Mutationen umgehen
- Den Überblick über eine 20-schrittige Sequenz behalten

**Die Idee:** Statt 20 einzelner Commands schreibt das LLM EIN JavaScript-Makro,
das in einer goja-VM alle Aktionen lokal orchestriert — mit Schleifen,
Bedingungen, Variablen und Fehlerbehandlung. Ein Tool-Call statt zwanzig.

## Warum goja?

- Pure Go, kein cgo — kein C-Toolchain, kein Cross-Compile-Problem
- ES5.1+ mit den meisten ES6-Features (arrow functions, template strings, Map, Set, Proxy)
- LLMs schreiben perfektes ES5/ES6-JavaScript — kein Training nötig
- Kein fs, kein net, kein process — Sandbox by default
- 6-7x schneller als otto, produktiv erprobt (k6, Grafana)
- Goroutine-sicher pro VM-Instanz (eine VM pro Macro-Run)
- ⌀7k Stars, aktiv maintained

**Nicht QuickJS** (via cgo): cgo = C-Toolchain, kein Cross-Compile, Build-Komplexität.
Goja ist die go-native Antwort auf QuickJS.

## Architektur

```
agent_run(command: "macro", args: {code: "..."})
  → dispatch "macro" case in daemon.go
    → macro.Run(code, session)  [NEU: internal/macro/]
      → goja.New() VM
      → Alle Commands als Globals registrieren
      → vm.RunString(code) mit Timeout-Kontext
      → Ergebnis serialisiert als JSON
```

### Neue Dateien

```
internal/macro/
  engine.go        — goja Runtime, Command-Registrierung, Run()
  engine_test.go   — Unit-Tests mit Mock-Session
  globals.go       — Mapping: Roderik-Action → goja-Funktion
  sandbox.go       — Timeout, Memory-Limit, verbotene Globals
```

### Integration in daemon.go

Dispatch um EINEN case ergänzen (Zeile ~515, neben "analyze-form"):

```go
case "macro":
    result, err := macro.Run(args.Code, session)
    if err != nil {
        return protocol.NewErrorResponse(req.ID, "MACRO_ERROR", err.Error())
    }
    return protocol.NewSuccessResponse(req.ID, result)
```

### MCP-Tool

Neuer Command im MCP-Tool-Set:

```json
{
  "name": "agent_macro",
  "description": "Execute a JavaScript macro in the goja sandbox. All Roderik commands are available as global functions.",
  "parameters": {
    "code": "string (required) — JavaScript code to execute"
  }
}
```

Der existierende Command-Bus (`agent_run`) dispatcht `macro` wie jeden anderen
Command — kein neues MCP-Tool nötig, nur ein neuer Command im Registry.

## goja Globals: das API-Mapping

Jeder existierende Roderik-Command wird als goja-Global-Funktion exponiert.
Das Mapping ist 1:1 und automatisch via Registry-Reflection.

### Phase 1 — Core Commands (MVP)

| Command | goja Global | Signature |
|---------|-------------|-----------|
| `open` | `load_url(url)` | → {title, url} |
| `get` | `get()` | → {title, url, readyState} |
| `click` | `click(ref)` | → {clicked: bool} |
| `mouse_click` | `mouse_click(x, y, retry?)` | → {attempts, changed} |
| `fill` | `fill(selector, text)` | → {filled: bool} |
| `fill_form_cdp` | `fill_form_cdp(values)` | → {filled: string[]} |
| `press` | `press(key)` | → {pressed: bool} |
| `type` | `type_text(text)` | → {typed: bool} |
| `wait` | `wait(type, target, ms)` | → {waited: bool} |
| `settle` | `settle(ms?)` | → {settled: bool} |
| `analyze_form` | `analyze_form(selector?)` | → {fields: [...], buttons: [...]} |
| `detect_changes` | `detect_changes()` | → {changed, added, removed} |
| `scroll_into_view` | `scroll_into_view(selector)` | → {scrolled: bool} |
| `snapshot` | `snapshot()`, `snapshot(maxDepth)` | → {refs: [...], text: "..."} |
| `capture_markdown` | `capture_markdown()` | → {markdown: "..."} |
| `run_js` | `run_js(code)` | → {result: any} |
| `evaluate` | `evaluate(code)` | → {result: any} |

### Phase 1b — Utility (ohne Browser-Interaktion)

| goja Global | Funktion |
|-------------|----------|
| `sleep(ms)` | Warte ms Millisekunden |
| `log(msg)` | Logge ins Daemon-Log (Debug) |
| `now()` | Aktueller Timestamp |

### Phase 2 — Erweiterte Commands

| Command | goja Global | Signature |
|---------|-------------|-----------|
| `network_list` | `network_list(filter?)` | → {requests: [...]} |
| `network_save` | `network_save(reqId, opts?)` | → {path: "..."} |
| `capture_screenshot` | `screenshot(selector?)` | → {path: "..."} |
| `find_best` | `find_best(goal)` | → {ref, confidence} |
| `act` | `act(ref, goal)` | → {result: "..."} |

### Phase 3 — Macro-Komposition

| goja Global | Funktion |
|-------------|----------|
| `macro(code)` | Makro aus Makro aufrufen (geschachtelt) |
| `retry(fn, attempts?, delay?)` | Funktion N mal wiederholen |
| `wait_until(fn, {timeout?, interval?, label?})` | Warten bis fn truthy liefert; ersetzt feste sleep-Schleifen (default 10s, 200ms) |
| `assert(condition, message)` | Assertion (wirft Error bei false) |

## Beispiel: bahn.de-Verbindungssuche als Makro

```javascript
// Lädt bahn.de, füllt Suchformular, startet Suche
// Das ist EIN agent_run("macro") statt ~15 einzelner Commands

try {
    // Seite laden
    load_url("https://www.bahn.de/buchung/start");
    settle(5000);

    // Formular analysieren
    var form = analyze_form();
    log("Formular gefunden: " + form.fields.length + " Felder");

    // Felder füllen (CDP trusted — accepted by bahn.de's µWeb framework)
    fill_form_cdp({
        "Start": "Vöhringen",
        "Ziel": "Nürnberg Hbf"
    });

    // Via-Felder
    var viaFields = form.fields.filter(function(f) {
        return f.label && f.label.indexOf("Via") >= 0;
    });
    if (viaFields.length >= 2) {
        scroll_into_view(viaFields[0].selector);
        mouse_click(viaFields[0].x + viaFields[0].width/2, viaFields[0].y + viaFields[0].height/2);
        fill(viaFields[0].selector, "Ulm Hbf");

        scroll_into_view(viaFields[1].selector);
        mouse_click(viaFields[1].x + viaFields[1].width/2, viaFields[1].y + viaFields[1].height/2);
        fill(viaFields[1].selector, "Ingolstadt Hbf");
    }

    // Datum setzen
    var dateField = form.fields.find(function(f) {
        return f.type === "date" || (f.label && f.label.indexOf("Datum") >= 0);
    });
    if (dateField) {
        mouse_click(dateField.x, dateField.y);
        fill(dateField.selector, "09.07.2026");
    }

    // Submit-Button finden und klicken
    var submitBtn = form.buttons.find(function(b) {
        return b.label && (b.label.indexOf("Suchen") >= 0 || b.label.indexOf("Verbindung") >= 0);
    });
    if (submitBtn) {
        mouse_click(submitBtn.x + submitBtn.width/2, submitBtn.y + submitBtn.height/2);
    } else {
        // Fallback: Enter auf dem letzten Feld
        press("Enter");
    }

    // Auf Ergebnisse warten
    var changes = wait("timeout", null, 10000);
    settle(3000);

    // Ergebnisse extrahieren
    var results = capture_markdown();
    return {
        status: "ok",
        title: get().title,
        results: results.markdown
    };

} catch (e) {
    return {
        status: "error",
        message: e.message || String(e),
        page: get()
    };
}
```

## Beispiel: Messenger-Extraktion als Makro

```javascript
// Extrahiert Nachrichten aus Facebook Messenger
// Muster: DOM-Walk mit Fehlerbehandlung

var messages = [];
var rows = run_js('document.querySelectorAll("div[role=row]")');

if (!rows || rows.length === 0) {
    return {status: "empty", message: "Keine rows gefunden"};
}

for (var i = 0; i < rows.length; i++) {
    var row = rows[i];

    // Timestamp-Zeilen überspringen
    var isHeader = run_js(
        'arguments[0].querySelector("h4") !== null',
        [row]
    );
    if (isHeader) continue;

    // Absender extrahieren
    var senderEl = run_js(
        'arguments[0].querySelector("span")',
        [row]
    );
    var sender = senderEl ? senderEl.textContent.trim() : "unknown";

    // Nachrichtentext
    var textEl = run_js(
        'arguments[0].querySelector("div[dir=auto]")',
        [row]
    );
    var text = textEl ? textEl.textContent.trim() : "";

    if (text) {
        messages.push({sender: sender, text: text});
    }
}

return {
    status: "ok",
    count: messages.length,
    messages: messages.slice(-20)  // Letzte 20
};
```

## Sandbox-Garantien

### Was das Makro KANN

- Alle Roderik-Commands als Funktionen aufrufen
- JavaScript: Schleifen, Bedingungen, Variablen, Arrays, Regex, Math, Date, JSON
- `log()`, `sleep()`, `now()` (Utility)
- `try/catch` für Fehlerbehandlung

### Was das Makro NICHT kann

- Kein `fetch()`, `XMLHttpRequest`, WebSockets
- Kein `require()`, `import`, `eval()` (rekursiv)
- Kein `setTimeout()`, `setInterval()` (kein Event-Loop)
- Kein Dateisystem-Zugriff
- Kein `process`, `global`, `globalThis` (Node.js-Globals)
- Kein Zugriff auf Go-interne Strukturen
- Timeout: 30 Sekunden (konfigurierbar)
- Kein rekursiver `macro()`-Aufruf in Phase 1

### Implementierung in sandbox.go

```go
func createVM() *goja.Runtime {
    vm := goja.New()

    // Verbotene Globals entfernen/überschreiben
    vm.Set("eval", goja.Undefined())
    vm.Set("Function", goja.Undefined())
    vm.Set("setTimeout", goja.Undefined())
    vm.Set("setInterval", goja.Undefined())

    // Kein Zugriff auf die goja.Runtime selbst
    // (goja hat kein globalThis/global in ES5.1)

    return vm
}
```

Das ist der entscheidende Unterschied zu Node.js `vm`-Modulen: goja hat von
Haus aus NULL Zugriff auf das Host-System. Es gibt kein `process`, kein
`require`, kein `fs`, kein `child_process`. Du musst alles EXPLIZIT als
Global registrieren. Security by absence.

## Implementierungs-Phasen

### Phase 1 — MVP (Core + Form-Automation)

**Ziel:** Erste lauffähige Makro-Engine mit den wichtigsten Commands.

1. `internal/macro/engine.go` — goja VM, Command-Registrierung per Reflection
2. `internal/macro/globals.go` — Mapping: Command → goja Global-Funktion
3. `internal/macro/sandbox.go` — Timeout, verbotene Globals
4. `daemon.go` — `case "macro"` im Dispatch
5. Command-Registry — `macro` als neuer Command mit Schema

**Commands in Phase 1:** load_url, get, click, mouse_click, fill, fill_form_cdp,
press, type_text, wait, settle, analyze_form, detect_changes, scroll_into_view,
capture_markdown, run_js, evaluate

**Utility:** sleep, log, now

### Phase 2 — Erweiterte Automation + Testing

1. Unit-Tests: `engine_test.go` mit Mock-Session
2. Integrationstest: bahn.de-Makro gegen Live-Seite
3. Netzwerk-Commands: network_list, network_save
4. Screenshot: screenshot()
5. find_best + act
6. Fehler-Diagnostik: Stacktraces mit Zeilennummern

### Phase 3 — Makro-Komposition + DX

1. Geschachtelte Makros: `macro(code)`
2. `retry(fn, attempts, delay)` — Retry-Logik
3. `assert(condition, message)` — Assertions
4. Makro-Vorlagen: `save_macro(name, code)` / `load_macro(name)`
5. Debug-Mode: `--macro-debug` Flag für verbose Logging
6. Makro-Templates in `assets/macros/` (bahn.de, Messenger, interrail, etc.)

### Phase 4 — Cross-Cutting

1. MCP: `agent_macro` als eigenes Tool (alias für `agent_run("macro")`)
2. Hermes-Skill: `roderik-goja-automation`
3. lait-Integration: lait schreibt Makros via Roderik-MCP
4. Performance-Benchmarks: Makro vs. sequentielle Commands
5. Dokumentation: `docs/goja-macro-engine.md`

## Integration mit lait / KleinKai

### lait als Makro-Autor

lait hat bereits TokenJuice-ähnliches Pruning. Mit Roderik-Makros wird der
Workflow:

1. lait plant Automation (z.B. "buche Bahn-Ticket von A nach B")
2. lait schreibt EIN JavaScript-Makro
3. lait ruft `agent_macro(code)` via Roderik-MCP
4. Makro läuft komplett im goja-Sandbox
5. lait bekommt Endergebnis zurück

Kein Token-Pruning nötig — der Output ist bereits das finale Resultat.

### Token-Ersparnis (Schätzung)

| Workflow | Ohne Makro | Mit Makro | Ersparnis |
|----------|-----------|-----------|-----------|
| bahn.de Suche | ~15 agent_run + 15 Responses | 1 agent_macro + 1 Response | ~90% |
| Messenger Extraktion | ~10 evaluate + 10 Responses | 1 agent_macro + 1 Response | ~85% |
| Formular-Strecke | ~20 Commands + DOM-Analyse | 1 agent_macro + 1 Response | ~92% |

Das ist TokenJuice auf System-Ebene: nicht Tool-Output komprimieren, sondern
Tool-Calls eliminieren.

## Risiken & Offene Fragen

1. **Error-Handling im Makro:** Wenn `fill()` fehlschlägt, soll das Makro
   abbrechen oder mit `undefined` weitermachen? Antwort: JavaScript-Fehler
   (throw) → Makro bricht ab und gibt Fehler zurück. Commands die `ok: false`
   zurückgeben sind KEIN Makro-Fehler — das Makro entscheidet via `if`.

2. **Ref-Invalidation:** Makros laufen länger als einzelne Commands. DOM-
   Mutationen können Refs invalidieren. Lösung: Makro-Code nutzt Selektoren
   statt Refs wo möglich, oder macht `snapshot()` vor kritischen Aktionen.

3. **Concurrency:** Zwei parallele `agent_macro`-Calls auf derselben Session?
   Antwort: Phase 1 lehnt ab (Session-Lock). Phase 2 erlaubt read-only Makros
   parallel.

4. **Makro-Templates vs. LLM-generiert:** Sollte es eine Bibliothek von
   getesteten Makro-Templates geben, die das LLM importiert? Antwort: Ja,
   Phase 3. `load_macro("bahn.de-search")` liefert Template, LLM modifiziert.

5. **Timeout:** 30s default. Bahn.de-Suche kann länger dauern (SPA-Rendering).
   Konfigurierbar pro Makro: `macro(code, {timeout: 60000})`.

## Abhängigkeiten

```go
// go.mod
require github.com/dop251/goja v0.0.0-20250630121105-...  // neueste Version
```

Keine weiteren Abhängigkeiten. goja ist pure Go, keine C-Bindings.

## Verifikation (Phase 1)

```bash
# Unit-Tests
cd /root/roderik
GOCACHE=$(pwd)/.cache GOMODCACHE=$(pwd)/.modcache go test ./internal/macro/ -v

# Integration: bahn.de-Makro via agent-client
cat > /tmp/test_bahn.js << 'EOF'
load_url("https://www.bahn.de/buchung/start");
settle(5000);
var form = analyze_form();
return {fields: form.fields.length, buttons: form.buttons.length};
EOF

/root/roderik/roderik_linux agent-client --session mcp-headless \
  macro --code "$(cat /tmp/test_bahn.js)"
```
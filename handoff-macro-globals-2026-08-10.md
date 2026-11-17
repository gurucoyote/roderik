# Handoff: Fehlende JS-Globals der goja-Makro-Engine ergänzen

Datum: 2026-08-10
Status: PLAN / Noch nicht umgesetzt
Dateien: internal/macro/engine.go, internal/macro/engine_test.go, davon abhängig
         internal/agent/daemon/daemon.go (nur als Referenz, kein Ändern nötig)

## Ziel

Die Roderik goja-Makro-Engine (`internal/macro/engine.go`) registriert eine Reihe
von JS-Global-Funktionen, die per `daemon.DispatchRequestUnlocked(...)` einzelne
Daemon-Aktionen aufrufen. Nicht jede verfügbare Daemon-Aktion hat ein Macro-Global.
Diese Handoff beschreibt, welche Globals sinnvoll nachgerüstet werden, in welcher
Reihenfolge und mit welchem Muster - damit eine neue Session das sauber und
testgedeckt umsetzen kann.

## Warum jetzt

Beim bahn.de-Test (10.08.2026) stellte sich heraus, dass ein Macro-Command mit
`type()` fehlschlug: `ReferenceError: type is not defined`. Viele Aktionen der CLI
(wie `type`, `fill`, `find_best`, `act`) haben kein Macro-Global, obwohl die
zugrunde liegenden Daemon-Handler existieren. Für robuste SPA-Automation in Makros
(lange Multi-Schritt-Flows statt viele Einzel-CLI-Calls) fehlen diese Bausteine.

## Bestandsaufnahme

Registrierte Macros (26) in engine.go, Zeilen wie `vm.Set("...")`:
open, settle, fill_form_cdp, evaluate, snapshot, wait, sleep, log, macro,
load_template, click, press, mouse_click, scroll_into_view, get, analyze_form,
detect_changes, content, capture_markdown, network_list, network_save,
network_idle, screenshot, retry, assert, now

Verfügbare Daemon-Aktionen (Dispatch-Switch in internal/agent/daemon/daemon.go,
Großteil ab Zeile 450):
ping, close, snapshot, pages, use, sync, close-tab, close-empty, cleanup,
bring-to-front, open, get, content, capture-markdown, capture-screenshot,
capture-pdf, evaluate, click, mouse-move, mouse-click, fill, type, press, wait,
network-list, network-save, network-set-logging, find-best, act, settle,
detect-changes, scroll-into-view, fill-form-cdp, analyze-form, fill-form,
network-idle, macro

## Diff: Daemon-Aktionen OHNE Macro-Global

- type            -> KEIN global (nur über fill-ähnlich via fill_form_cdp)
- fill            -> KEIN global (fill_form_cdp ist der trusted-CDP-Weg, aber fill fehlt)
- fill-form       -> KEIN global
- find-best       -> KEIN global
- act             -> KEIN global (semantische Aktion, sehr nützlich für SPAs)
- mouse-move      -> KEIN global (mouse_click existiert)
- pages           -> KEIN global (Tab-Listing)
- use             -> KEIN global (aktiven Tab wählen)
- sync            -> KEIN global
- close-tab       -> KEIN global
- close-empty     -> KEIN global
- cleanup         -> KEIN global
- ping            -> trivial, ggf. weglassen
- close           -> KEIN global (Daemon schliessen? gefährlich - NICHT empfehlen)
- bring-to-front  -> KEIN global (nützlich im Desktop-Mode)
- capture-screenshot -> global "screenshot" existiert; checken ob es auf capture-screenshot routet
- capture-pdf     -> KEIN global (selten gebraucht, optional)
- network-set-logging -> KEIN global (eher Debug)

## Empfehlung: welche zuerst (priorisiert)

Phase 1 - Kern für SPA-Formular-/Interaktions-Makros (Bahn/Booking/Interrail):
1. type(target, text)        -> Daemon "type". Nachbau von click/press-Muster.
2. fill(target, text)        -> Daemon "fill". (fill_form_cdp ist schon da, aber fill
                                ist der selbe Simpler-Pfad wie CLI `fill`.)
3. find_best(intent, opts?)  -> Daemon "find-best". Nützlich für "Suche den Button/Input".
4. act(intent, opts?)        -> Daemon "act". Semantische Aktion; KLEINER Scope als
                                find_best, oft der richtige Einstieg.
5. mouse_move(x, y, button?) -> Daemon "mouse-move". Ergänzt mouse_click.

Phase 2 - Tab-/Session-Orchesterung (falls Makros je mehrere Tabs brauchen):
6. pages()               -> Daemon "pages"
7. use(indexOrTargetId)  -> Daemon "use"
8. close_tab(target)     -> Daemon "close-tab"
9. bring_to_front(target?) -> Daemon "bring-to-front" (Desktop-Mode)

Phase 3 - Debug/Edge (optional, niedrige Priorität):
10. capture_pdf(...)     -> nur falls PDF-Capture in Makros gebraucht wird
11. network_set_logging(enable) -> Debug
12. cleanup()            -> falls nötig

NICHT empfehlen: `close`, `sync` als globale Namen zu exposen (Risiko/Verwechslung;
`close` könnte den Daemon/Browser schliessen). Falls doch, nur mit klarer Doku und
Guard.

## Implementierungsmuster (Vorlage, an click orientiert)

In engine.go registrieren, immer über `daemon.DispatchRequestUnlocked(ctx, r.session,
r.cfg, req)` - das stellt sicher, dass die Macro-Globals dieselben Daemon-Handler
(und damit den resolveTargetDesktop-/Rebound-Fix) nutzen wie die CLI.

Beispiel type:
```go
// type(target, text) → dispatch "type"
vm.Set("type", func(call goja.FunctionCall) goja.Value {
    target := call.Argument(0).String()
    text := call.Argument(1).String()
    params, _ := json.Marshal(map[string]any{"target": target, "text": text})
    req := protocol.Request{Version: 1, ID: "macro-type", Action: "type", Params: params}
    resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
    return responseToGojaValue(vm, resp, "type")
})
```

Namenskonvention:
- CLI-Action-Hyphen -> Unterstrich im Global (mouse-click -> mouse_click,
  fill-form -> fill_form, find-best -> find_best, bring-to-front -> bring_to_front).
- Empfehlung: NUR die oben priorisierten Ergänzen; keine Dead-Duplikate von
  fill_form_cdp erzwingen.

## Rückgabewert / Fehler

`responseToGojaValue(vm, resp, name)` existiert und wrappt Success/Error konsistent
(Fehler werfen Exception, die im Makro `try/catch` bzw. `retry()` abgefangen werden
kann). Kein neues Fehler-Handling nötig - dem bestehenden Muster folgen.

## Tests

- `internal/macro/engine_test.go`: IT gibt es bereits eine Liste erwarteter Global-
  Namen (ca. Zeile 154 in engine_test.go). Nach dem Hinzufügen MUSS diese Liste um
  die neuen Namen ergänzt werden, sonst schlägt TestNewRunner/Global-List-Test fehl.
- Für jedes neue Global mindestens einen kleinen Unit-Test analog zu den bestehenden
  Macro-Tests: prüfen, dass das Global existiert und bei leerer Session einen
  sinnvollen Fehler (z.B. "no active page") zurückgibt - KEIN Reset des Repos auf
  "no tests". Der Macro-Test läuft gegen einen echten/simulierten Session; auf
  bestehende Muster in engine_test.go schauen.
- Nach jeder Änderung: `GOFLAGS=-mod=mod go test ./internal/macro/ ./internal/agent/daemon/`
  und `GOFLAGS=-mod=mod CGO_ENABLED=0 go build -o roderik_linux .`

## Verifikation / Abnahme

Live gegen bahn.de (oder interrail.eu) mit einem Macro, das bisher fehlschlug:
```js
open('https://www.bahn.de');
sleep(6000);
// Overlay schliessen, Start/Ziel fuellen, Suchen - mit type statt fill_form_cdp
click('@e3');           // Schliessen-Overlay (oder per Ref)
snapshot();
type('@e5','Illertissen');
sleep(2000);
snapshot();             // Autocomplete-Option sichtbar
click(NEUER_REF);       // Bahnhof wählen
...
```
Erwartung: kein `ReferenceError: type is not defined` mehr; gleiche Robustheit wie
CLI (resolveTargetDesktop-Rebound greift auch in Makros).

## Kontext aus der Session (warum die Handler schon robust sind)

- Daemon-Handler für click/fill/type nutzen seit Commit 787dd12 + 4ca1a2e
  `resolveTargetDesktop(...)`, das bei stale backend-node-Refs rebound+retried
  (verhindert "context deadline exceeded" -> "no active page" auf schweren SPAs).
- Macro-Globals gehen über `DispatchRequestUnlocked` -> denselben Daemon-Dispatch,
  erben also automatisch die Fixes. Es müssen KEINE rod-Aufrufe im Macro-Package
  direkt gemacht werden.

## Aufräum-/Hinweispunkte für die neue Session

- `load_template`-Mechanik und `retry`/`assert`-Helfer existieren schon und sollten
  für die neuen Globals wiederverwendet werden (kein eigenes Retry bauen).
- engine.go ist ~466 Zeilen; die Globals sind ein langes `registerGlobals`-Methode.
  Neue Globals dort sortiert (etwa neben verwandten) einfügen, nicht nach Schema F
  ans Ende klatschen, sonst wird die Methode unübersichtlich.
- Kein Push/Fetch ohne Aufforderung; nur lokale Commits.

# Roderik Shadow-DOM CDP-Fill — Implementierungsplan

Stand: 08.08.2026
Status: Step 1 committed (FillScript shadow scan), Step 2 pending

## Problem

`handleFillFormCDP` in `daemon.go` findet Shadow-Inputs jetzt per JS
(FillScript-Patch vom 08.08.2026, committed in `3761e03`), aber der
CDP-Fill-Schritt (`DOMQuerySelector`) kann sie nicht auflösen, weil
CDP nicht durch Shadow-Roots schaut. Resultat: Felder werden "skipped".

## Datenfluss

```
FillScript (JS)                    daemon.go                       CDP
  collectInputs()                   parse findResult
  → findet Inputs in ShadowDOM      → lokales fillField struct
  → host-Info vorhanden (!)         → KEIN ShadowHost-Feld (!)
  → buildSelector(el)               → DOMQuerySelector(sel)
    → nur Input, nicht Host           → nodeID=0 für Shadow-Inputs
  → filled.push({key,selector,type})  → skipped
```

**Lücke**: Die host-Info, die collectInputs schon sammelt, wird weder im
FillScript-Rückgabewert noch im Go-Code transportiert.

## Task Breakdown

### Task 1: FilledField + FillScript um ShadowHost erweitern

Datei: `internal/agent/forms/fill.go`

1. **FilledField struct** (Zeile 17-21):
   - Feld `ShadowHost string json:"shadow_host,omitempty"` hinzufügen

2. **FillScript JS** (Zeile 144-154, die `for (const key in values)`-Schleife):
   - `findField` muss nicht nur das Element, sondern auch den host zurückgeben
   - Dafür: `findField` gibt jetzt `{el: element, host: hostElement}` zurück statt nur `element`
   - `filled.push` inkludiert `shadow_host: c.host ? c.host.id || c.host.getAttribute('aria-label') || '' : ''`

3. **fillField lokales struct in daemon.go** (Zeile 2292-2295):
   - `ShadowHost string json:"shadow_host,omitempty"` hinzufügen

### Task 2: CDP-Fill-Branch für Shadow-Elemente

Datei: `internal/agent/daemon/daemon.go`

1. Im Fill-Loop (nach Zeile 2314, `val := values[ff.Key]`):
   - Wenn `ff.ShadowHost != ""`:
     - Per JS-evaluate den Wert setzen (Host per ID finden, shadowRoot durchstechen, native setter nutzen)
     - Events dispatchen (input + change, bubbles+composed)
     - Bei Erfolg: filled.append; bei Misserfolg: skipped.append
     - `continue` (CDP-Pfad überspringen)
   - Sonst: bestehender CDP-Pfad (DOMQuerySelector etc.)

2. Evaluate-Script (Go-Template):
```go
script := fmt.Sprintf(`(function(){
    var host = document.getElementById(%q);
    if (!host || !host.shadowRoot) return 'fail:no-host';
    var input = host.shadowRoot.querySelector('input, select, textarea');
    if (!input) return 'fail:no-input';
    var nativeSetter = Object.getOwnPropertyDescriptor(
        HTMLInputElement.prototype, 'value'
    );
    if (nativeSetter && nativeSetter.set) {
        nativeSetter.set.call(input, %q);
    } else {
        input.value = %q;
    }
    input.dispatchEvent(new Event('input', {bubbles:true, composed:true}));
    input.dispatchEvent(new Event('change', {bubbles:true, composed:true}));
    return 'ok';
})()`, ff.ShadowHost, val, val)
```

3. Evaluate-Aufruf (analog zu Zeile 2284-2286):
```go
evalRes, evalErr := proto.RuntimeEvaluate{
    Expression:    script,
    ReturnByValue: true,
}.Call(page)
```

4. Ergebnis parsen: wenn `result.value == "ok"` → filled, sonst → skipped

### Task 3: Build-Verifikation

```bash
cd /root/roderik && go build -o roderik_linux .
# Erwartet: Build erfolgreich, keine compile errors
```

Kein Live-Test gegen Interrail-Seite, da Desktop-Mode mit user interaction nötig.

## Betroffene Dateien (Übersicht)

| Datei | Änderung | Zeilen |
|---|---|---|
| `internal/agent/forms/fill.go` | FilledField + ShadowHost, FillScript-Rückgabe | ~10 |
| `internal/agent/daemon/daemon.go` | fillField struct, evaluate-Branch | ~35 |

## Nicht-Tasks (out of scope)

- Kein Live-Test gegen Interrail (braucht Desktop-Chrome + User-Interaktion)
- Kein Refactoring des bestehenden CDP-Fill-Pfads
- Kein Ansatz B (/deep/ combinator) oder C (Hybrid) — nur Ansatz A
- goja-macro-engine-plan.md bleibt unangetastet

## Implementierungs-Reihenfolge

1. fill.go: Struct + FillScript (Task 1)
2. daemon.go: Struct + evaluate-Branch (Task 2)
3. Build (Task 3)
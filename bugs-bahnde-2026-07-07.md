# Roderik Bugs - entdeckt bei bahn.de Automatisierung (07.07.2026)

## Bug 1: `click` hängt auf React-SPAs (context deadline exceeded) — GEFIXT 07.07.2026

**Schweregrad:** Hoch (blockiert Grundfunktionalität)
**Status:** Gefixt. `reboundDesktopPage`-Fallback in `handleClick` eingebaut (Commit folgt).

**Reproduktion:**
1. `agent-client --session mcp-headless open "https://www.bahn.de/buchung/start"`
2. `agent-client --session mcp-headless click "@e5"` (oder jeder andere @ref auf einem React-Element)

**Fix:** `handleClick` erkennt jetzt `isDesktopTransientError` (context deadline exceeded, target closed, websocket: close etc.) und ruft `reboundDesktopPage()` auf, um eine frische Page zu holen und den Click zu wiederholen.
Das gleiche Muster wurde in `handlePress`, `handleEvaluate` und `handleOpen` bereits im Commit `e7b40e0` verwendet.

**Workaround (falls nötig):** `evaluate` mit `element.click()` oder `element.focus()` + `press Enter`/`press Space`.

---

## Bug 2: `fill` hängt auf React-SPAs — GEFIXT 07.07.2026

**Schweregrad:** Hoch (blockiert Grundfunktionalität)
**Status:** Gefixt. `reboundDesktopPage`-Fallback in `handleFill` und `handleType` eingebaut.

**Fix:** Selbes Muster wie Bug 1: transient-error-Erkennung + rebound.

---

## Bug 3: Daemon wird nach fehlgeschlagenem `click`/`fill` unresponsive — MITIGIERT 07.07.2026

**Schweregrad:** Mittel
**Status:** Durch Bug-1/2-Fix mitigiert. Der Rebound holt eine frische Page statt die korrupte weiterzuverwenden.

**Restrisiko:** Falls der Rebound selbst fehlschlägt, wird der ursprüngliche Fehler returned. Der Daemon sollte dann nicht mehr unresponsive sein, da `reboundDesktopPage` `session.Page` auf nil setzt und eine frische Verbindung aufbaut.

---

## Bug 4: Python-MCP-Client instabil bei sequentiellen Commands

**Schweregrad:** Niedrig (CLI-Modus ist zuverlässiger Workaround)
**Status:** Unverändert. Nicht Teil dieser Bugfix-Session.

---

## Zusätzlich gefixt in dieser Session

- `handleMouseMove`: reboundDesktopPage-Fallback bei transient error
- `handleMouseClick`: reboundDesktopPage-Fallback bei transient error (sowohl MoveTo als auch Click)
- Neue Tests: `TestHandleClickRequiresTarget`, `TestHandleClickNoPage`, `TestHandleFillRequiresTarget`, `TestHandleFillNoPage`, `TestHandleTypeRequiresTarget`, `TestHandleTypeNoPage`, `TestIsDesktopTransientErrorPatterns`, `TestIsDesktopTransientErrorNil`

---

## Erfolgreicher Workaround (funktioniert):

```bash
CLI="/root/roderik/roderik_linux agent-client --session mcp-headless"

# Feld per JS füllen mit React-kompatiblem Event-Dispatch:
$CLI evaluate '
var cb = document.querySelectorAll("[role=combobox]")[0];
cb.focus();
cb.value = "Vöhringen";
cb.dispatchEvent(new KeyboardEvent("keydown", {key: "V", bubbles: true, cancelable: true}));
cb.dispatchEvent(new Event("input", {bubbles: true}));
'

# 2s warten auf Autocomplete-Dropdown

# Per Pfeiltasten auswählen:
$CLI press ArrowDown
$CLI press Enter
```

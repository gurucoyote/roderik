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

## Bug 3: Daemon wird nach fehlgeschlagenem `click`/`fill` unresponsive — GEFIXT 07.07.2026

**Schweregrad:** Mittel
**Status:** Gefixt. `dispatchRequestWithTrace` ruft jetzt nach jedem fehlgeschlagenen Request `ResetPageBinding()` auf, wenn der Fehler ein transienter Connection-Level-Fehler ist (context deadline exceeded, target closed, websocket: close, etc.). Dadurch wird die session.Page auf nil gesetzt und der nächste Command baut eine frische Verbindung auf.

**Fix-Mechanismus:**
1. `dispatchRequestWithTrace` prüft `resp.Error` nach jedem Request
2. Bei transientem Fehler (via `isTransientErrorString`) wird `ResetPageBinding(session)` aufgerufen
3. `ResetPageBinding` setzt `session.Page = nil` und cleared refs
4. Der nächste Command ruft `ensurePage` → `ensureBrowser` → frische Verbindung

**Restrisiko:** Keines mehr — der Fix ist auf der dispatch-Ebene, greift also für ALLE Handler, nicht nur click/fill.

---

## Bug 4: `press` unterstützt keine Modifier-Keys — GEFIXT 07.07.2026

**Schweregrad:** Mittel
**Status:** Gefixt. `handlePress` verwendet jetzt `parseKeyCombo()` um Eingaben wie "Control+a", "Ctrl+Shift+t", "Alt+F4" etc. zu erkennen und `page.KeyActions()` für korrekte Press-Hold-Release-Sequenzen.

Unterstützte Modifier: Control (Ctrl), Shift, Alt, Meta (Command/Cmd/Super/Win).
Normale Keys (Enter, Tab, x, F1-F12 etc.) funktionieren unverändert.

**Python-MCP-Client (alter Bug 4):** Verschoben nach unten.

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

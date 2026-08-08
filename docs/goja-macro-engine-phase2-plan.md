# Roderik goja Macro Engine — Ausbaustufe 2: Quick Wins & High ROI

Stand: 08.08.2026
Basis: Phase 1 abgeschlossen (13 Globals, 2 Templates, 12 Tests, Integration getestet)

## Bewertungsmatrix

Jedes Item bewertet nach:
- **Aufwand:** LOW (< 30min) / MED (30-90min) / HIGH (> 90min)
- **ROI:** Wie viel manuelle Arbeit/Tokens/Roundtrips spart es?
- **Risiko:** Wie wahrscheinlich sind unerwartete Probleme?

---

## TIER 1 — Heute machbar, sofortiger Nutzen

### 1.1 `analyze_form` Global (Aufwand: LOW, ROI: HOCH)

**Warum:** Jedes Formular-Template (bahn.de, Interrail, Google Flights) braucht
Feld-Koordinaten fuer trusted `mouse_click` + `fill`. Ohne `analyze_form` muessen
Templates raten wo die Input-Felder sind.

**Was:** Daemon-Command existiert bereits (`analyze-form`), nur als Global wrappen.
Rueckgabe: `{fields: [{label, type, x, y, width, height, selector}], submitButtons: [...]}`

**Code:** 15 Zeilen in engine.go. Null neue Daemon-Logik.

### 1.2 `analyze_form` + `mouse_click` + `fill_form_cdp` Workflow im bahn.de-Template (Aufwand: LOW, ROI: HOCH)

**Warum:** Das existierende bahn.de-Template nutzt `fill_form_cdp` ohne vorherige
Koordinate-Erkennung. Mit `analyze_form` → `mouse_click` → `fill` kann es
robuster mit Anti-Bot-SPAs umgehen (µWeb auf bahn.de).

**Was:** bahn-de-search.js updaten: erst `analyze_form`, dann Feld-Koordinaten
fuer mouse_click nutzen, dann CDP-Fill.

### 1.3 `detect_changes` Global (Aufwand: LOW, ROI: MEDIUM)

**Warum:** Nach Button-Klicks pruefen ob sich was geaendert hat. Templates koennen
damit entscheiden ob ein Retry noetig ist, statt blind `settle(5000)`.

**Was:** Daemon-Command existiert (`detect-changes`). Rueckgabe:
`{changed: true/false, additions: [...], removals: [...], fingerprint: {...}}`

**Code:** 10 Zeilen in engine.go.

### 1.4 `content` und `capture_markdown` Globals (Aufwand: LOW, ROI: MEDIUM)

**Warum:** Templates scrapen derzeit Ergebnisse per `evaluate("document.body.innerText")`.
`content` gibt strukturiertes HTML/Text, `capture_markdown` konvertiert zu Markdown
— beides besser fuer LLM-Konsum als raw innerText.

**Was:** Daemon-Commands existieren. `content(full)` → HTML oder Text.
`capture_markdown(selector?)` → Markdown-String.

**Code:** Je 10-12 Zeilen.

### 1.5 Template: interrail-pass-search.js (Aufwand: LOW, ROI: HOCH)

**Warum:** Interrail-Reservierungen sind ein Hauptanwendungsfall. Das existierende
bahn.de-Wissen (µWeb, CDP-Fill, evaluate-Fallback) direkt uebertragbar.

**Was:** Neues Template mit `analyze_form` → `mouse_click` → `fill_form_cdp` →
`evaluate`-Fallback → Ergebnis-Scraping. Platzhalter wie bahn.de.

---

## TIER 2 — Diese Woche, grosse Hebelwirkung

### 2.1 Retry-Wrapper in der Engine (Aufwand: MED, ROI: HOCH)

**Warum:** Jedes Template hat derzeit manuelles try/catch. Ein Built-in-Retry
reduziert Template-Code um ~30% und macht Fehlerbehandlung konsistent.

**API:**
```javascript
retry(function() {
    click(".search-button");
}, {attempts: 3, delay: 1000});
```

**Was:** Neue `retry(fn, opts)` Global-Funktion. fn wird N mal aufgerufen,
bei Exception wird gewartet und retried. Timeout pro Versuch.

**Code:** ~30 Zeilen in engine.go.

### 2.2 Template-Library mit `load_template(name, params)` (Aufwand: MED, ROI: HOCH)

**Warum:** Heute muss das LLM Templates per `skill_view` laden, Platzhalter
substituieren, und per `macro --code` senden. Das sind 3 Roundtrips.
Mit `load_template` reicht EIN Macro-Call: `load_template("bahn-de-search", {...})`.

**API:**
```javascript
var result = load_template("bahn-de-search", {
    start: "Vöhringen",
    ziel: "Nürnberg Hbf"
});
```

**Was:** Neue Global-Funktion die per `skill_view` das Template laedt,
`{{PLACEHOLDER}}` ersetzt, und `vm.RunString` rekursiv aufruft.

**Code:** ~40 Zeilen + Skill-View-Integration in engine.go.

### 2.3 `screenshot` Global (Aufwand: MED, ROI: MEDIUM)

**Warum:** Fuer Debugging unverzichtbar. Ein Screenshot sagt mehr als 100 Zeilen
DOM-Text. Besonders bei "warum hat der Klick nicht funktioniert?"-Fragen.

**Was:** Daemon-Command existiert (`capture-screenshot`). Gibt base64 PNG zurueck.

**Code:** 15 Zeilen. Aber: Binary-Handling im Macro-Rueckgabewert muss bedacht werden
(base64-String in map[string]any).

### 2.4 Fehler-Diagnostik: JS-Stacktraces mit Zeilennummern (Aufwand: MED, ROI: MEDIUM)

**Warum:** Aktuell: `GoError: dispatch error: ...` ohne Zeilennummer. Templates
sind 100+ Zeilen — ohne Stacktrace ist Fehlersuche mühsam.

**Was:** `vm.RunString` laeuft mit eigenem Code, goja gibt ohnehin Zeilennummern.
Fehler-Message um Macro-Zeilennummer anreichern.

**Code:** ~20 Zeilen in Run().

---

## TIER 3 — Naechster Sprint, fundamentale Verbesserungen

### 3.1 MCP-Tool `agent_macro` (Aufwand: MED, ROI: HOCH) — MIGHT NOT IMPLEMENT

**Warum:** lait/KleinKai koennen Makros nur per CLI `agent-client macro --code`
aufrufen. MCP-Tool macht es zum First-Class-Tool im Hermes-Universum —
mit Schema-Validierung, Timeout, Fehlerbehandlung.

**Warum nicht:** MCP-Server ist kein Prioritäts-Feature von Roderik mehr.
Die CLI + `agent_run`-Dispatch reichen für den aktuellen Use-Case.
Wird nur implementiert wenn lait/KleinKai-Integration es aktiv braucht.

**Was:** MCP-Registry-Eintrag existiert bereits (Story 3). Nur als eigenes
MCP-Tool registrieren (nicht nur ueber agent_run).

### 3.2 `network_list` + `network_save` Globals (Aufwand: MED, ROI: MEDIUM)

**Warum:** Messenger-Voice-Capture-Workflow braucht Network-APIs fuer Audio-Downloads.
Aktuell umstaendlich ueber separate `network_*` Commands.

**Was:** Daemon-Commands existieren. `network_list(filter)` → Request-Liste.
`network_save(requestID, filename)` → Datei speichern.

### 3.3 Geschachtelte Makros (Aufwand: HIGH, ROI: MEDIUM)

**Warum:** `load_template` ruft intern `vm.RunString` auf — das ist bereits
geschachtelt. Explizites `macro(code)` innerhalb eines Makros wuerde
Sub-Routinen ermoeglichen.

**Was:** `macro(code)` Global der `r.Run(code)` aufruft. Aber: Timeout, Context,
und Session-Lock muessen beachtet werden.

### 3.4 `assert` + `now` Globals (Aufwand: LOW, ROI: LOW)

**Warum:** `assert(condition, msg)` fuer Invarianten-Checks. `now()` fuer
Timestamp in Logs. Nett, aber nicht kritisch.

---

## Zusammenfassung: In 2 Stunden zu 80% Abdeckung

| # | Item | Aufwand | ROI | Typ |
|---|------|---------|-----|-----|
| 1.1 | `analyze_form` Global | 15min | ★★★ | Neuer Global |
| 1.2 | bahn.de mit analyze_form | 20min | ★★★ | Template-Update |
| 1.3 | `detect_changes` Global | 10min | ★★ | Neuer Global |
| 1.4 | `content` + `capture_markdown` | 20min | ★★ | Neue Globals |
| 1.5 | interrail-pass-search.js | 30min | ★★★ | Neues Template |
| 2.1 | `retry(fn, opts)` | 45min | ★★★ | Neuer Global |
| 2.2 | `load_template(name, params)` | 60min | ★★★ | Engine-Feature |
| 2.3 | `screenshot` Global | 20min | ★★ | Neuer Global |
| 2.4 | Stacktraces mit Zeilennummern | 20min | ★★ | Engine-Fix |
| 3.1 | MCP `agent_macro` Tool | 45min | ★★★ | MCP-Integration (MIGHT NOT IMPLEMENT) |
| 3.2 | `network_*` Globals | 30min | ★★ | Neue Globals |
| 3.3 | Geschachtelte Makros | 90min | ★★ | Engine-Feature |
| 3.4 | `assert` + `now` | 15min | ★ | Neue Globals |

**Empfohlene Reihenfolge:**
1. Erst TIER 1 komplett (1.1–1.5) — ~95min, sofort nutzbar
2. Dann 2.1 + 2.2 — ~105min, Template-Code halbiert sich
3. Dann 2.3 + 2.4 — ~40min, Debugging wird praktikabel
4. TIER 3 nach Bedarf
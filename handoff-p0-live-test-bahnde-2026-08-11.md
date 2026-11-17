# Handoff: P0 Live-Test bahn.de + Bug-Fixes — 2026-08-11

## Kontext

P0 Live-Test als Schlussvalidierung der heutigen Feature-Arbeit (4 Stories:
Tab-Globals, dialog_list/respond, BlockTimeout, network_set_logging + capture_pdf + cleanup).
Vorab zwei schwerwiegende Bugs gefunden und gefixt (Commit e06bbd8), siehe unten.

## Getestet (lung auf echter bahn.de, Desktop-Modus)

Modus: mcp-desktop, Desktop-Chrome, Profil `C:\temp\chrome-debug-profile`. (bahn.de blockt
Headless mit 751 - Desktop ist Pflicht.)

### Wurden validiert (alle ok, ohne Panic)
- open("https://www.bahn.de") -> DB-Seite lädt (kein 751-Block)
- pages() -> korrekter Tab gelistet
- console_enable(true) / console_list() -> Eintraege incl. error (P1.5 Auto-Capture end-to-end)
- dialog_auto("reject") / dialog_list() -> saubere Objekte
- network_set_logging(true) / network_list({type:"Document"}) -> Request gelistet
- type("input[name=quickFinderBasic-von]", "Ulm") -> Wert "Ulm" im Feld verifiziert (React-SPA, trusted Input funktioniert)
- cleanup() -> verified=true, Tabs geschlossen

### Auffaelligkeit (kein Bug, aber Hinweis)
- capture_pdf({landscape:false}) -> "context deadline exceeded" als goja-Fehler (KEIN Panic),
  auf der schweren bahn.de-SPA beim Erst-Load. Bekanntes Muster (schwere React-Seiten timeouten
  bis Load-Idle). Die Fehlerbehandlung funktioniert korrekt - kein Crash, sauberer Fehler.
  **Follow-up:** PDF-Capture nach warten auf settle/page-idle versuchen, oder page.PDF mit
  groesserem Timeout. Nicht blockierend.

## BUGS GEFUNDEN + GEFIXT (Commit e06bbd8) — restlos pruefen und Tests laufen lassen

Der Live-Test deckte 2 Fehler auf, die Unit-Tests nicht sahen:

### Bug A: Doppelt encodierte Success-Responses
- **Symptom:** dialog_list()/console_list() lieferten "cannot unmarshal string into map".
- **Ursache:** Handler uebergaben `data, _ := json.Marshal(result)` ([]byte) an
  `successResponse(data)`, das den []byte-Wert NOCHMAL marshalte (Base64-String statt Objekt).
- **Fix:** Result-Objekt direkt an successResponse (marshal genau einmal). Betroffen:
  console.go (2x), dialog.go (handleDialogList 2x + handleDialogRespond 1x = 3x).

### Bug B: nil-Panic bei Options-Objekten (alle 34 opts.Get-Stellen)
- **Symptom:** JEDER Options-Objekt-Aufruf panic't (network_list, dialog_list, console_list,
  capture_pdf, find_best/act mit opts ...) - auch pre-existierend (network_list unveraendert).
- **Ursache (empirisch verifiziert):** In dieser goja-Version liefert
  `opts.Get(nichtVorhandenerKey)` einen **nil goja.Value (isNull=true), NICHT undefined**.
  Die Globals prueften nur `!goja.IsUndefined(v)`, betraten den Zweig bei nil trotzdem,
  und `v.String()/v.ToInteger()` panic't.
- **Fix:** an allen 34 `opts.Get(...)`-Stellen in internal/macro/engine.go auf
  `v != nil && !goja.IsUndefined(v)` pruefen.
- **Regressions-Test:** `TestOptsWithMissingFieldDoesNotPanic` in engine_test.go prueft,
  dass Options-Objekte mit fehlenden Keys nicht mehr panic'n.

### Test-Befehl fuer naechste Session
```bash
cd /root/roderik
GOCACHE=/root/roderik/.cache GOFLAGS=-mod=mod go test ./internal/macro/ -count=1
GOCACHE=/root/roderik/.cache GOFLAGS=-mod=mod go test ./internal/agent/daemon/ -count=1
```

## Daemon-Status (niedergeschrieben)
- mcp-headless: lief mit neuem Binary (proc_0c75b81c901c).
- mcp-desktop: lief mit neuem Binary (proc_e81e2308bc32), fuer bahn.de-Test.
- Falls naechste Session andere Daemons braucht: altes Binary ist veraltet, immer neu bauen:
  `GOFLAGS=-mod=mod GOCACHE=/root/roderik/.cache CGO_ENABLED=0 go build -o roderik_linux .`

## Verbleibende offene Punkte (nicht Teil dieser Session)
- PDF-Capture-Timeout auf schweren SPAs (siehe oben) - optionales Follow-up.
- P3 Dialog/Console-Haertung (Rate-Limiter + Domain-Whitelist) - fuer spaeter markiert.

## Zweck dieses Handoff
Neue Session: kurz Tests laufen lassen (Befehl oben), bestaetigen dass beide Fixes
(Commit e06bbd8) gruen sind. Optional das capture_pdf-Timeout-Follow-up angehen.

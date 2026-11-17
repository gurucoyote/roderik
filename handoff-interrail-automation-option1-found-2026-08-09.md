# Handoff: Option 1 (Interrail Station-Search-API + Commit-Diagnose)

Datum: 09.08.2026 (Abend, fortgesetzte Session nach handoff-interrail-automation-option1-stations-api.md)
Status: KERN GELÖST, aber End-to-End-Commit noch nicht stabil. Diese Datei fasst die
Session zusammen, damit der naechste Agent nicht die Diagnose wiederholen muss.

## Was Option 1 wollte (siehe vorheriger Handoff)

Station-Search-API des Interrail-Buchungs-Widgets finden, per curl reproduzieren,
und die Station per ID robust setzen - ohne den fragilen Dropdown-Klick.

## ERGEBNIS 1: Station-Search-Endpoint gefunden und per curl verifiziert (KERN GELÖST)

PUBLIKER Endpoint, KEIN Auth-Token noetig:

```
https://api.timetable.eurail.com/v2/locations?input=<suchtext>
```

- Gleicher Host wie die Timetable-API (api.timetable.eurail.com).
- Query-Parameter heisst **input** (q/search/name -> 400 "Missing required request parameters").
- Headers: Accept: application/json, User-Agent: Mozilla/5.0, ggf. Origin: https://www.interrail.com.
- api.reservations.eurail.com braucht dagegen Auth (MISSING_AUTHENTICATION_TOKEN) -> abgewiesen.

Response = JSON-Array, je Element:
```json
{
  "station": "PARIS MONTPARNASSE (France)",   // UPPERCASE + Land
  "id": "108799999",                            // UIC/Station-ID = timetable origin/destination
  "geocoordinates": {"lat": 48.840084, "lon": 2.319082},
  "stopId": "A=1@O=PARIS MONTPARNASSE (France)", // HAFAS
  "city": false,
  "trainStation": true
}
```

Alle 11 bekannten Station-IDs per API gegenverifiziert - stimmen alle:
Paris Montparnasse 108799999, Paris Est 8711300, Laval 8747840, Voehringen 8002239,
Ulm Hbf 8029103, Stuttgart Hbf 8029034, Karlsruhe Hbf 8014228, Rennes 8747100,
Le Mans 8739600, Paris Gare de Lyon 8775858, Paris Nord 8727100.

## ERGEBNIS 2: Wurzelursache der Intermittenz identifiziert

Der UI-Commit ist NICHT nur "fragil im Detail", sondern haengt an einer SYSTEMISCHEN
Umgebungsbedingung:

- Wenn der Daemon an eine **stale oder minimierte Chrome-Instanz** anhaengt
  (Daemon-Log: "found DevToolsActivePort; attaching without launching"),
  dann sind `press()`, `mouse_click()`, `type`, `fill` DEGRADIERT:
  * Klicks registrieren nicht (document.activeElement bleibt BODY, nicht das Feld)
  * press() insertet nichts (shadow-input.value bleibt zuverlaessig "")
  * Value-Readback ist dann nutzlos
  * NUR `evaluate` (Runtime.evaluate) und `fill-form-cdp` (Raw/proto-CDP, Commit d15304f)
    funktionieren in diesem Zustand noch.
- Auf einer **frischen Chrome-Session** funktionieren press()/mouse_click()/Readback
  zuverlaessig: ich habe Origin "Paris Montparnasse (France)" erfolgreich committet
  (Value klebt, Panel schliesst). 
- `RODERIK_DESKTOP_MINIMIZED=1` scheint Input zusaetzlich zu destabilisieren - bei
  Automatisierung weglassen.

### Recovery fuer zuverlaessigen Input

```bash
pkill -9 -f roderik_linux; sleep 1
/mnt/c/Windows/System32/taskkill.exe /F /IM chrome.exe   # WICHTIG: Windows-Chrome killen
rm -f /root/.config/roderik/agent/mcp-desktop.sock
# Daemon neu starten (ohne MINIMIZED bitte)
```
Wichtig: ALLEIN den Daemon neu zu starten haengt an der Alten Chrome weiter.
Ein frischer Start erkennt man am Log "no existing Chrome DevTools endpoint
detected; launching Chrome" + NEUE ws-ID.

## ERGEBNIS 3: Widget-Verhalten (was der naechste Agent wissen muss)

- Das Widget löst Station-Autocomplete NICHT per Netzwerk pro Tastendruck auf.
  fetch/XHR-Taps zeigen nur Clarity-Analytics, keinen Station-Request. Die
  Stationen kommen aus einem clientseitig gebuendelten Datensatz.
- Die Station-ID steckt NICHT in DOM-Attributen der Option (`data-cy`=
  tt-search-form-location-suggestion o.ä.) und NICHT in React/memoizedProps.
- `fill-form-cdp {'Where from?':'X','Where to?':'Y'}` befuellt BEIDE Felder
  ZUVERLÄSSIG und löst die echte Station-Suche aus (15+ reale Optionen mit korrekten
  Namen). Commit des Klicks bleibt aber auf degradierter Session fragil.
- Commit-Verifikation: auf frischer Session via shadow-input.value (enthaelt nach
  Commit "Paris Montparnasse (France)"); Option "Commit = Panel schliesst".
- Der "Set your country..."-Text (roh im body innerText) steckt in der Header-
  Navigation (HEADER.navigation), NICHT in einem beherrschbaren cl-modal. Kein
  Gate-Modal, das man schliessen muesste.

## Offene Punkte / naechste Schritte

1. [ ] Git-Commit der Skill-Patches (nach skill-git-audit-Konvention):
       cd ~/.hermes/skills && git add -A && git diff --cached --quiet || \
       git commit -m "patch: interrail-train-automation + roderik-goja-automation — Station-Search-API /v2/locations + frische-Chrome-Voraussetzung"
2. [ ] End-to-End-Lauf finalisieren: Daemon+Chrome FRISCH starten (vgl. Recovery),
       dann laeuft das gehärtete Template durch und feuert SEARCH.
3. [ ] Template-Referenz: resetting /root/.hermes/skills/devops/roderik-goja-automation/
       templates/interrail-search-option1.js (hat den frisch-Chrome-Kommentar im Kopf;
       VALUE-basierte Commit-Verifikation statt "option still visible").
4. [ ] Optional: testen, ob RODERIK_DESKTOP_MINIMIZED die Input-Reliability verschlechtert.

## Skills (bereits gepatcht, noch NICHT committet)

- interrail-train-automation/SKILL.md: /v2/locations-Endpoint + Schema + 11 verif. IDs;
  "Booking: TEIL-automatisierbar" statt "NICHT automatisiert".
- roderik-goja-automation/SKILL.md: Abschnitt "Frische Chrome-Session als Voraussetzung"
  (Recovery mit taskkill chrome.exe) + Station-Autocomplete-Datenquelle.
- templates/interrail-search-option1.js: gehärtetes Template (neu).

## Environment / Quickstart (unveraendert)

Repo: /root/roderik (Branch master). Binary: /root/roderik/roderik_linux
Session: mcp-desktop (Desktop-Chrome, Profil C:\temp\chrome-debug-profile).
CLI="/root/roderik/roderik_linux agent-client --session mcp-desktop"
Makro-Timeout 240s. Netzwerk-Globals (goja): network_list, network_save,
network_idle. (network_set_logging existiert NICHT als goja-Global; per CLI
`$CLI network-set-logging true` aktivieren.) Macro-`--code`-Flag erwartet den Code
in einem IIFE `(function(){...})()`, sonst "Illegal return statement".
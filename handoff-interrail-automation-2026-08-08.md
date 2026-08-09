# Handoff: Roderik Interrail-Reservierungsautomation untersuchen

Datum: 08.08.2026 (Abend)
Status: URSACHE GEFUNDEN UND BEHOBEN (09.08.2026). Siehe Abschnitt "RESOLUTION" unten.

## Ziel

Automatisiere die Sitzplatz-Reservierung auf der Interrail-Website
(https://www.interrail.eu/en/book-reservations) per Roderik Desktop-Mode.
Hintergrund: Martin ist blind (Screenreader), kommt an Cloudflare-CAPTCHAs
und dem schwierigen Shadow-DOM-UI nicht manuell vorbei. Er braucht die Automation.

## Das konkrete Symptom, das wir gerade untersuchen

`fill-form-cdp` auf der Interrail-Reservierungsseite schlägt fehl:

```
$CLI fill-form-cdp --values '{"Where from?":"Paris Montparnasse","Where to?":"Laval"}'
> {"filled":[],"skipped":["Where from?","Where to?"],"submitted":false}
```

Früher auch: `Error: fill-form-cdp: find fields: context deadline exceeded`.

ABER: Derselbe findField-Code, manuell per evaluate im Browser ausgeführt,
FINDET beide Felder korrekt:

```
> {"filled":["Where from? -> host:origin","Where to? -> host:destination"],"skipped":[]}
```

Das heißt: Die Shadow-DOM-Bridge und die findField-Logik sind KORREKT.
Aber der tatsächlich über fill-form-cdp laufende FillScript-Code findet
nichts. Es gibt einen Datenfluss/Serialisierungs-Bug zwischen dem
Go-FillScript-Template und dem tatsächlich im Browser ausgeführten JS.

## Was wir bereits geändert haben

1. `daemon.go` handleFillFormCDP: RuntimeEvaluate Timeout 30000 → 60000
   (Zeile ~2365). Build ok. Mögliche Verbesserung, aber NICHT die Ursache
   des filled=0-Problems.

## RESOLUTION (09.08.2026) — Root Cause gefunden und behoben

**Symptom war korrekt, die vermutete Ursache war es NICHT.** Der
FillScript-Template-Code ist fehlerfrei (per Go-Test bewiesen, gültiges JS),
und das Widget war sogar sofort bereit (kein SPA-Render-Problem).

**Das eigentliche Problem lag in `handleFillFormCDP` Step 2 (Shadow-Fill).**

Ablauf:
- Step 1 (findField) lief korrekt und fand beide Hosts (origin/destination).
- Step 2 führt das Shadow-Fill-Script aus, das den Wert setzt und den
  rohen JS-String `'ok'` zurückgibt (CDP ReturnByValue).
- Der Go-Code machte `json.Unmarshal(raw, &struct{Value string})`.
  `raw` ist dabei der nackte String `"ok"` — kein Objekt `{"value":"ok"}`.
  Das Unmarshal schlägt fehl, `result.Value` bleibt leer, `== "ok"` ist
  false → jedes Shadow-Feld wurde still `skipped`.

Fix (daemon.go, commit d15304f): Wert direkt per `evalRes.Result.Value.Str()`
lesen und mit "ok" vergleichen (gson.JSON-API), statt ins Struct zu parsen.

Verifiziert live auf interrail.eu/book-reservations:
`{"filled":[{"key":"Where from?","selector":"origin","type":"shadow-cdp"},{"key":"Where to?","selector":"destination","type":"shadow-cdp"}],"skipped":[],"summary":"cdp-filled 2, skipped 0"}`
Beide Shadow-Inputs (origin, destination) waren physisch befüllt.

## Kontext: Was in dieser und vorherigen Sessions passierte

### 08.08. Vormittag: API-Wahrheit gefunden
- MCP-Server `@flo-thereal/interrail-mcp-server` hatte Timezone-Bug
  (departure ohne Z → als UTC interpretiert statt CEST) + inkonsistente
  Resultate. RAUSGEWORFEN.
- Direkte curl-Abfragen an `api.timetable.eurail.com/v2/timetable` als Ersatz.
- WICHTIG: Die API liefert LOKALZEIT (CEST), KEIN Z-Suffix im Response.
  Keine +2h Konvertierung nötig! Das Z fehlt.
- Skill `interrail-train-automation` neu geschrieben (~/.hermes/skills/
  productivity/interrail-train-automation/) mit korrekter Methode + Station-IDs.
- Planung.md in /root/aila/martin-texte/HelenAndRobinHandfasting/ aktualisiert.

### Verifizierte Verbindungen (Planung.md, CEST/Lokalzeit)
- Hinfahrt (3.9.): Vöhringen 09:05 → Ulm 09:23 → ... → Karlsruhe 11:30 → Paris 14:07 (TGV 9574)
- Paris→Laval (5.9.): Paris Montparnasse 13:40 → Laval 14:55 (TGV 8087, 12 EUR)
- Laval→Paris (12.9.): Laval 12:03 → Paris Montparnasse 13:15 (TGV 8710, 12 EUR)
- Rückfahrt (13.9.): Paris 13:52 → Stuttgart 17:04 (TGV 9575), dann ICE/RB nach Vöhringen
- Reservierungs-Strategie: franz. TGV über Interrail.eu (QR für SNCF-Gates),
  deutsche ICE/IC über bahn.de (Gutscheine vorhanden).

### 08.08. Abend: Google-Flights-Lektion (aus Session-History)
Gleiche SPA-Probleme wurden gestern bei Google Flights gelöst:
1. XHR-Polling statt settle() — SPAs laden Daten NACH DOM-Render.
   Polling auf €-Zeichen im body.innerText, max 12x3s.
2. Consent-Bypass: CONSENT-Cookie vor Navigation setzen.
3. **Macro-Engine**: EIN Tool-Call mit lokalem Loop statt 20 Roundtrips.
   Goja-Makros (roderik-goja-automation Skill + Templates) existieren.

## Roderik-Stand

- Repo: /root/roderik (Branch master, 111 Commits ahead of origin)
- Daemon: /root/roderik/roderik_linux (Go, ~5MB ELF)
- Desktop-Mode: RODERIK_DESKTOP_MINIMIZED=1 RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1
  agent-daemon --session mcp-desktop --desktop --profile "C:\\temp\\chrome-debug-profile"
- CLI: /root/roderik/roderik_linux agent-client --session mcp-desktop
- Neue Actions im Build: fill-form-cdp, scroll-into-view, detect-changes,
  analyze-form, macro (goja-Engine, Commit 3f551c4).
- Shadow-DOM-Fill-Bridge (Commit 3f551c4): FillScript findet Shadow-Inputs,
  FilledField hat ShadowHost, daemon nutzt JS-evaluate für Shadow-Elemente.

## Die Interrail-Reservierungsseite (DOM-Struktur)

Die Seite https://www.interrail.eu/en/book-reservations hat denselben
Timetable-Widget wie die Fahrplan-Seite. Custom Elements:

```
cl-input#origin        → shadow input placeholder "Where from?"
cl-input#destination   → shadow input placeholder "Where to?"
cl-input#timepicker-rtt → "10:00"
cl-datepicker          → Jahr/Stunde/Minute shadow inputs
cl-button (SEARCH)     → shadow button, text "SEARCH"
```

Autocomplete: [role=listbox] mit [role=option] "Laval (France)".
User ist via chrome-debug-profile eingeloggt (wichtig für Buchung).

## Vermutete Fehlerursachen (zum Prüfen)

A. **FillScript-Template-Serialisierung**: Das Go-Template in fill.go
   nutzt fmt.Sprintf mit %q. Prüfen ob das JS korrekt escaped wird,
   insb. die Placeholder "Where from?" (Leerzeichen, Fragezeichen).
   Manuell läuft es, per Template nicht.

B. **scope-Auflösung**: In FillScript wird `scope = document`. Prüfen
   ob die collectInputs die shadowRoots auf dieser Seite wirklich sieht
   wenn sie über das Template ausgeführt werden (nicht manuell).

C. **derive: DevTools-Fenster**: Beim Desktop-Mode wird evtl. ein anderer
   Target/ein DevTools-Tab angesprochen als die eigentliche Seite.

D. **Der eigentliche Debug-Schritt**: Den GENAUEN FillScript-String, den
   Go an den Browser schickt, ausgeben und mit dem manuell funktionierenden
   JS vergleichen. Kann über einen temporären Log oder durch einzelnes
   Ausführen des kompilierten Scripts via run_js/evaluate passieren.

## Nächste Schritte (empfohlener Weg)

1. GENAUEN FillScript-String von Go abfangen (Debug-Log oder unit test).
2. Vergleich: warum manuell OK, per Template filled=0.
3. Wenn Serialisierung das Problem ist: fill.go-`FillScript` fixen.
4. Danach: Interrail-Suche als goja-Macro bauen (XHR-Polling + Consent-Bypass
   Pattern aus google-flights-search.js übernehmen).
5. Template ins Skill roderik-goja-automation (templates/interrail-search.js).

## Wichtige Dateien

- /root/roderik/internal/agent/forms/fill.go — FillScript + FilledField (+ ShadowHost)
- /root/roderik/internal/agent/daemon/daemon.go — handleFillFormCDP (Zeile ~2348)
- /root/roderik/cmd/agent_client.go — CLI-Cmd-Einträge
- /root/.hermes/skills/devops/roderik-form-automation/SKILL.md — Formular-Automation
- /root/.hermes/skills/devops/roderik-goja-automation/ — Makro-Engine + Templates
- /root/.hermes/skills/devops/roderik-interactive-browser/SKILL.md — Desktop-Session
- /root/.hermes/skills/productivity/interrail-train-automation/SKILL.md — API-Methode
- /root/aila/martin-texte/HelenAndRobinHandfasting/Planung.md — Reiseplan + Verbindungen

## Feste Facts zur Interrail-API (nicht X!) für spätere Nutzung

- Endpunkt: https://api.timetable.eurail.com/v2/timetable
- Parameter: origin, destination, timestamp (Z/UTC!), tripsNumber (1-6), currency, lang
- Response: LOKALZEIT (CEST), kein Z-Suffix — NICHT +2h addieren
- Station-IDs: Paris Montparnasse=108799999, Paris Est=8711300, Laval=8747840,
  Vöhringen=8002239, Ulm=8029103, Stuttgart=8029034, Karlsruhe=8014228

## CLI-Quickstart (Daemon neu starten)

```bash
pkill -9 roderik_linux; sleep 2
rm -f /root/.config/roderik/agent/mcp-desktop.sock
# Background: RODERIK_DESKTOP_MINIMIZED=1 RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1 \
#   /root/roderik/roderik_linux agent-daemon --session mcp-desktop --desktop \
#   --profile "C:\\temp\\chrome-debug-profile" 2>/tmp/roderik-desktop.log
# Wait: test -S /root/.config/roderik/agent/mcp-desktop.sock
CLI="/root/roderik/roderik_linux agent-client --session mcp-desktop"
```
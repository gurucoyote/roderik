# Roderik bahn.de Automatisierung — Workflow & Bug-Report

Stand: 07.07.2026

## Ziel

Automatisierte Verbindungssuche auf bahn.de per Roderik (Headless-Mode).

## Requirements (Beispiel-Suche)

- Start: Vöhringen → Bahnhof, Vöhringen (Iller)
- Ziel: Nürnberg Hbf
- Datum: Donnerstag 09.07.2026
- Zeit: Ankunft ~20:00 (Ankunft-Modus, nicht Abfahrt)
- Via: Ulm Hbf (nicht Neu-Ulm — Mobilitätsdienst)
- Via: Ingolstadt Hbf
- Nur Nahverkehr (RE, RB, RS, S-Bahn — kein ICE/IC/ECE)
- Keine Bus-Verbindungen (Mobilitätsdienstuntauglich)

## User-Präferenzen (Martin)

- Schwerbehindert → Nahverkehr kostenlos
- Mobilitätsdienst gebucht → braucht Bahnhof-zu-Bahnhof, kein Bus
- Sieht nicht → Screenreader-Nutzer, Textausgabe bevorzugt

## Bewährter Workflow (was funktioniert)

### Setup

```bash
# Bauen
cd /root/roderik && go build -o roderik_linux .

# Daemon starten (headless)
pkill roderik_linux; sleep 1
rm -f /root/.config/roderik/agent/mcp-headless.sock
/root/roderik/roderik_linux agent-daemon --session mcp-headless 2>/tmp/roderik_headless.log &
sleep 3
```

### CLI-Kommandos (agent-client)

```bash
CLI="/root/roderik/roderik_linux agent-client --session mcp-headless"
```

### Schritt 1: Seite laden

```bash
$CLI open "https://www.bahn.de/buchung/start"
sleep 8  # SPA-Rendering abwarten
```

### Schritt 2: Start + Ziel per fill-form-cdp

`fill-form-cdp` nutzt CDP Input.insertText (isTrusted=true) und wird vom
µWeb-Framework akzeptiert.

```bash
$CLI fill-form-cdp --values '{"Start":"Vöhringen","Ziel":"Nürnberg Hbf"}'
sleep 2
```

PITFALL: Manchmal wird ein Feld "skipped". Dann das Kommando wiederholen.

### Schritt 3: Dropdown-Optionen per JS-Klick auswählen

Das Framework öffnet Autocomplete-Dropdowns als `[role="listbox"]` mit
`[role="option"]`-Kindern. Direkter JS-Klick funktioniert:

```bash
$CLI evaluate '
var allLb = document.querySelectorAll("[role=listbox]");
for (var i=0; i<allLb.length; i++) {
  var lb = allLb[i];
  if (lb.offsetParent !== null) {
    var opts = lb.querySelectorAll("[role=option]");
    for (var j=0; j<opts.length; j++) {
      var t = opts[j].innerText;
      if (t.indexOf("Bahnhof, Vöhringen") > -1 || t.trim() === "Nürnberg Hbf") {
        opts[j].click();
      }
    }
  }
}
'
```

PITFALL: Es gibt mehrere Listboxen auf der Seite (Start, Ziel, Klasse).
Immer mit `offsetParent !== null` auf Sichtbarkeit prüfen.

### Schritt 4: Suchen klicken

```bash
$CLI evaluate '
var btns = document.querySelectorAll("button");
for (var i=0; i<btns.length; i++) {
  if ((btns[i].innerText||"").trim() === "Suchen" && btns[i].offsetParent !== null) {
    btns[i].click(); break;
  }
}
'
sleep 6
```

### Schritt 5: Ergebnisse scrapen

```bash
$CLI evaluate 'document.body.innerText'
```

### Dialog/Overlay-Interaktion (Verkehrsmittel, Zwischenhalte)

```bash
# Verkehrsmittel-Dialog öffnen
$CLI evaluate '
var btns = document.querySelectorAll("button");
btns[20].click();  // Index kann variieren, nach "Verkehrsmittel" suchen
'
sleep 2

# "Nur Nahverkehr" auswählen (role=option, id="elementId-listitem-1")
$CLI evaluate 'document.querySelector("#elementId-listitem-1").click();'
sleep 0.5

# "Übernehmen" klicken
$CLI evaluate '
var btns = document.querySelectorAll("button");
for (var i=0; i<btns.length; i++) {
  if (btns[i].innerText.trim() === "Übernehmen" && btns[i].offsetParent !== null) {
    btns[i].click(); break;
  }
}
'
```

## Bekannte Bugs

### Bug 1: `click` hängt auf µWeb-SPAs (context deadline exceeded) — GEFIXT 07.07.2026

**Status:** Gefixt. `reboundDesktopPage`-Fallback in `handleClick`.

### Bug 2: `fill` hängt auf µWeb-SPAs — GEFIXT 07.07.2026

**Status:** Gefixt. `reboundDesktopPage`-Fallback in `handleFill` und `handleType`.

### Bug 3: Daemon wird nach fehlgeschlagenem click/fill unresponsive — GEFIXT 07.07.2026

**Status:** Gefixt. `dispatchRequestWithTrace` resettet Page-Bindung bei transientem Fehler.

### Bug 4: `press` unterstützt keine Modifier-Keys — GEFIXT 07.07.2026

**Status:** Gefixt. `handlePress` parst jetzt Combos wie "Control+a", "Ctrl+Shift+t", "Alt+F4" etc.
und verwendet `page.KeyActions()` für korrekte Press-Hold-Release-Sequenzen.

**Syntax:**
- `press "Control+a"` → Ctrl+A (Select All)
- `press "Ctrl+Shift+t"` → Ctrl+Shift+T (Reopen closed tab)
- `press "Alt+F4"` → Alt+F4 (Close window)
- `press "Shift+Tab"` → Shift+Tab (navigate backwards)
- `press "Meta+v"` / `press "Command+v"` → Paste (macOS)

**Aliase:** Ctrl=Control, Cmd=Command=Meta=Super=Win

**Normale Keys unverändert:** `press Enter`, `press Tab`, `press x` etc. funktionieren wie vorher.

## Blocker: Datum-Picker — GELOST 07.07.2026

**Status:** Gelost. JS-Wert-Setzung + input/change-Events funktionieren auf der
aktuellen bahn.de (entgegen fruherer Annahme). Kein Virtual-DOM-Reset mehr.

### Losung: evaluate mit direktem Input-Setzen

Der Date-Picker besteht aus 5 Input-Feldern im Overlay `.quick-finder-zeitauswahl-content__gray-overlay`:

| Feld | Selector | aria-label | Beispiel |
|------|----------|-----------|---------|
| Tag | `._dayInput` | Tag | 09 |
| Monat | `._monthInput` | Monat | 07 |
| Jahr | `._yearInput` | Jahr | 2026 |
| Stunde | `.test-hours-input` | Stunden | 20 |
| Minute | `.test-minutes-input` | Minuten | 00 |

Kein `name`-Attribut, aber uber CSS-Klasse und aria-label ansprechbar.

**Workflow (3 evaluate-Aufrufe):**

```bash
CLI="/root/roderik/roderik_linux agent-client --session mcp-headless"

# 1. Date-Picker offnen
$CLI evaluate '
var btns = document.querySelectorAll("button");
for (var i=0; i<btns.length; i++) {
  if ((btns[i].innerText||"").indexOf("Hinfahrt") > -1 && btns[i].offsetParent !== null) {
    btns[i].click(); break;
  }
}
'
sleep 2

# 2. Datum + Zeit setzen + ubernehmen
$CLI evaluate '
var ov = document.querySelector(".quick-finder-zeitauswahl-content__gray-overlay");
if (!ov) { JSON.stringify({error:"picker not open"}); } else {
  var setVal = function(sel, val) {
    var el = ov.querySelector(sel);
    if (el) { el.focus(); el.value = val; el.dispatchEvent(new Event("input",{bubbles:true})); el.dispatchEvent(new Event("change",{bubbles:true})); }
  };
  setVal("._dayInput", "09");
  setVal("._monthInput", "07");
  setVal("._yearInput", "2026");
  setVal(".test-hours-input", "20");
  setVal(".test-minutes-input", "00");

  // Confirm
  var btns = document.querySelectorAll("button");
  for (var i=0; i<btns.length; i++) {
    if (btns[i].innerText.trim() === "Übernehmen" && btns[i].offsetParent !== null) {
      btns[i].click();
      JSON.stringify({done:true, date:"09.07.2026", time:"20:00"});
    }
  }
}
'

# 3. Verifizieren
$CLI evaluate 'document.body.innerText.match(/\\d+\\..*Hinfahrt/)?.[0] || "check failed"'
# Erwartet: "9. Juli, ab 20:00"
```

**Ankunft-Modus:** Der "Ankunft"-Tab muss VOR dem Datum-Setzen geklickt werden
(siehe Button "Abfahrt" / "Ankunft" im Picker-Overlay).

### Warum die alte Annahme falsch war

Die ursprungliche Annahme (Juni 2026): "uWeb Virtual-DOM verwirft DOM-Anderungen".
Getestet 07.07.2026: JS `element.value = "09"` + `dispatchEvent("input")` +
`dispatchEvent("change")` funktioniert. Entweder hat bahn.de das Framework
geandert, oder der Virtual-DOM-Reset tritt nur unter bestimmten Bedingungen auf
die wir nicht reproduzieren konnten.

## Framework-Erkenntnisse

bahn.de nutzt **µWeb** (kein React). Erkennbar an:
- `uwsVNode`-Property auf DOM-Elementen
- `_value`-Property statt React-Fiber
- `DBWeb*`-Custom-Element-Namen (DBWebDialogPlugin, DBWebTimePickerInput etc.)

Das Framework hat ein eigenes Virtual-DOM, das DOM-Änderungen bei
Re-Rendern überschreibt. Nur CDP-Input-Events (`fill-form-cdp`) werden
als "trusted" akzeptiert und in den internen State übernommen.

## Erfolgreicher Test-Run

Datum: 07.07.2026 (heute, nicht gewünschter Donnerstag)
Route: Vöhringen → Nürnberg Hbf
Ergebnisse erfolgreich gescraped (5 Verbindungen gefunden).

Beste Nahverkehr-Verbindung (heute):
- 17:10 Vöhringen → 20:17 Nürnberg Hbf (3h 07min, 4x)
- RS7 → RE75 → RB15 → RE80 → RB16
- Umstieg RE75 in Illertissen (8 Min, Gl.3→Gl.1)
- WARNUNG: Baustelle 30.06.-09.08., Ersatzverkehr mit Bussen möglich

Mobilitätsdienst-Buchung (09.07.2026):
- 17:09 Vöhringen → 20:52 Nürnberg Hbf
- RS7 → RB15 → RE1
- Via Ulm Hbf + Ingolstadt Hbf
- Alles Nahverkehr, keine Busse

## Nachste Schritte (Bugfix-Session)

1. ~~Datum-Picker-Problem losen (hochste Prio)~~ GELOST 07.07.2026 — JS-Input-Setzen funktioniert
2. ~~`press`-Befehl um Modifier-Keys erweitern (Control+a etc.)~~ GEFIXT e4fa17c
3. ~~`click`-Befehl auf uWeb-SPAs fixen~~ GEFIXT bc35ac3
4. ~~`fill`-Befehl auf uWeb-SPAs fixen~~ GEFIXT bc35ac3
5. ~~Daemon-Resilienz nach fehlgeschlagenen Commands verbessern~~ GEFIXT 3389517

## Bugfix-Verifikation (Live-Test 07.07.2026 18:42)

Getestet auf https://www.bahn.de/buchung/start mit headless daemon:

| Bug | Test-Kommando | Ergebnis |
|-----|--------------|----------|
| 1 (click) | `click '@e5'` (Cookie-Button) | Sofort reagiert, kein Hang |
| 2 (fill) | `fill '@e18' 'Vohringen'` | Sofort reagiert, Wert im Feld bestatigt |
| 3 (unresponsive) | `click '@e999'` dann `evaluate` | Daemon blieb responsive ("DAEMON_ALIVE") |
| 4 (modifier) | `press 'Control+a'` dann `press 'Delete'` | Select-All + Delete funktioniert |

Alle 4 Bugs sind live auf bahn.de verifiziert gefixt.
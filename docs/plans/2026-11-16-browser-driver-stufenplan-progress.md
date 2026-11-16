# Fortschritt: Browser-Treiber (Entkopplung, wand, Altlasten)

Stand: 2026-11-16 21:05

## Stufe 1 - abgeschlossen

- [x] roderik-o7w Import-Guard. Rot mit 21 Dateien gesehen, dann grün.
      proto und input sind ausgenommen: CDP-Konstanten, keine Treiberlogik.
- [x] roderik-zn1 Adapterpaket internal/browserdriver mit Typaliasen,
      Launch, Attach, LookPath, NewPage. Sechs Unit-Tests.
- [x] roderik-2gt Call-Sites umgestellt: browser, markdown, snapshot,
      daemon (settle, console, dialog, network, daemon), desktop, cmd.
      Launch und Attach kommen jetzt aus dem Adapter. Commit 5707307.
- [x] roderik-6ja Smoke-Suite, sechs Pfade, scripts/browser-smoke.sh.
- [x] roderik-0l8 Messung in docs/notes/2026-11-16-rod-kopplung.md.

## Stufe 2 - teilweise abgeschlossen

- [x] roderik-xie Import-Tausch auf wand rc.4, Commit 37f191c. go-rod und
      go-rod/stealth sind aus go.mod und go.sum verschwunden, lazyjson ersetzt
      gson, x/sys steigt 0.27.0 auf 0.30.0 als Nebenwirkung.
- [x] roderik-jw6 stealth als eigener Patch, Commit cd205ac. Anwendung über
      EvalOnNewDocument statt der 187k-Zeichen-Nutzlast; Subtest prüft
      navigator.webdriver und window.chrome.
- [x] roderik-p8o Device und Attach, live an Chrome 157 geprüft: eigener
      Session-Name am selben Port und Profil, kein Scaffold-Tab, echter
      Windows-UA, webdriver false, visibilityState visible, press Tab trusted.
      Beleg: docs/notes/2026-11-16-desktop-attach-wand.md. Offen bleibt nur
      Maus-Klick und fill im Desktop-Modus als eigener Testfall.
- [x] roderik-y55 Fehlerklassifikation in internal/drivererr, alter rod- und
      neuer wand-Wortlaut, Commit f78c06d.
- [x] roderik-4qv Navigate-Commit-Semantik, gemessen an Chrome 157: einfache
      Navigation committet vor der Rückkehr, Redirect-Kette braucht den
      Load-Wait weiter, Download-Ziel scheitert in rund 18 ms mit eigenem Fehler,
      Timeout nennt jetzt URL und Dauer über browserdriver.Navigate.
      Beleg: docs/notes/2026-11-16-navigate-semantik.md, Commit 3307181.
- [x] roderik-w00 Abnahme Stufe 2 am echten Messenger-Playbook: Anhang ohne
      neuen Tab, 51 Refs, Klick auf Chats, Klick ins Suchfeld, trusted
      "wandprobe" getippt und wieder geleert, Thread-Liste unverändert.
      Beleg: docs/notes/2026-11-16-abnahme-stufe2-messenger.md.

Stufe 2 ist damit vollständig abgeschlossen.

## Stufe 3 - offen

- [x] roderik-zto Pin-Politik. internal/browserdriver/version.go liest nach
      Connect einmal getVersion, Fenster aus dem Pin abgeleitet (Pin-Major und
      drei davor), eine Logzeile bei Abweichung. Beleg: docs/notes/browser-driver-pins.md.
      Befund dabei: das lokale Alpine-Chromium ist 144, der Pin 155 - die
      Smoke-Suite läuft also außerhalb des Support-Fensters.
- [x] roderik-4jy rebound messen. Zaehler in der Session, erfasst am einzigen
      Choke-Point reboundDesktopPage, Delta pro Request als Feld rebound=V/E in
      der bestehenden request-end-Zeile. Drei Unit-Tests ohne Chrome, zwei
      Gegenproben (Zaehleraufruf entfernt, Logfeld entfernt, beide rot).
      Echter Lauf: eigene Session am Desktop-Chrome 157, Messenger, 3x
      snapshot + 2x evaluate, ueberall rebound=0/0. Beleg:
      docs/notes/2026-11-16-rebound-messung.md.
- [x] roderik-5ad rebound bauen - ohne Code geschlossen: die Messung traegt
      keinen Rueckbau (0/0 im ruhigen Lauf, kein Pfad als nie eintretend
      belegt). Die fehlende zweite Messung unter gestoertem Kontext liegt als
      roderik-njp vor.
- [x] roderik-5jm JS-Helper - Annahme widerlegt, ohne Umbau geschlossen:
      queryElements und der Helper-Pfad ueberleben in wand rc.4 eine
      Navigation. Vier Browser-Tests hinter RODERIK_RUN_BROWSER_TESTS=1
      bleiben als Regressionsschutz. Beleg: docs/notes/2026-11-16-js-helper-probe.md.

## Build-Status

- `go build ./...` - PASS
- `go vet ./...` - PASS
- `go test ./...` - PASS mit `TMPDIR=/tmp`; der lange Scratch-Pfad bricht den
  Unix-Socket-Test in `internal/agent/client` ("bind: invalid argument").
- `scripts/browser-smoke.sh` - 6/6 grün in 1,6 s gegen Chromium.
- CLI-Kette am gebauten Binary - open example.com, snapshot (@e1 link),
  click @e1, danach snapshot auf iana.org. Alles grün.

## Befunde

- rods Launcher panikt bei Flag-Namen mit "=". Der Adapter gibt deshalb
  Name/Wert-Paare weiter; Regressionstest vorhanden.
- Der Import-Guard verbietet go-rod auch im Testcode; deshalb sind alle
  Testdateien mit umgestellt und go-rod ist wirklich aus dem Modul.
- Der SSRF-Guard blockt file:// und 127.0.0.1. Lokale Proben laufen deshalb
  über den httptest-Server im Test, nicht über die CLI.
- Dein Desktop-Chrome ist Version 157, wand pinnt das Protokoll auf 155. Die im
  Desktop-Test benutzten Domänen verhalten sich unverändert; als Risiko für
  Randdomänen notiert und gehört in roderik-zto (Pin-Politik).
- Commit 5707307 trägt zusätzlich Desktop-Arbeit, die schon vor der Sitzung
  uncommittet war (desktop.go, probe_configured_port_test.go, tab_flood_test.go).

## Nächster Task

Vier Entscheidungen vom 2026-11-16 sind umgesetzt:

- roderik-psp ist zu: eine überholte Navigation (net::ERR_ABORTED) wird lokal
  in browserdriver markiert und nur an der Navigate-Stelle in handleOpen
  angenommen, drivererr bleibt unverändert. Rot-Grün belegt, Commit 6232791.
- roderik-njp ist zu: open und evaluate feuern und sind tragend, snapshot
  feuert nicht, click und fill werden von der Ref-Gültigkeit abgefangen.
  13 Stellen bleiben ungemessen, der Harness liegt bereit.
- Das lokale Chromium 144 unter dem Pin 155 ist als bewusste Lücke in
  docs/notes/browser-driver-pins.md festgehalten, kein Upgrade.
- Neu angelegt: roderik-xev, Stufe 2.7, Testfall für Maus-Klick und fill im
  Desktop-Modus. Es blockiert das Epic roderik-9rv.

Damit ist der nächste Arbeitsschritt roderik-xev; das Epic schließt danach.

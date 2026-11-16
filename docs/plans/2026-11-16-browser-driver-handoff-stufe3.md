# Handoff: Stufe 3 des Browser-Treiber-Umzugs

## Stand nach der Sitzung vom 2026-11-16 (abends)

Stufe 3 ist abgearbeitet. Commits dieser Sitzung: e2c645e (roderik-zto),
f880f0e (roderik-4jy), e5c0486 (5ad zu, njp angelegt), 484cd39 (roderik-5jm).

- roderik-zto: internal/browserdriver/version.go loggt einmalig, wenn die
  Browserversion ausserhalb des Fensters aus dem wand-Pin liegt (heute 152..155).
  Beleg docs/notes/browser-driver-pins.md mit der Upgrade-Routine.
  Befund: das lokale Alpine-Chromium ist 144, also selbst unter dem Fenster.
- roderik-4jy: Zaehler fuer Rebind-Versuche/-Erfolge, Delta pro Request als
  Feld rebound=V/E in der bestehenden request-end-Zeile. Ruhiger Desktop-Lauf
  ergab 0/0. Beleg docs/notes/2026-11-16-rebound-messung.md.
- roderik-5ad: ohne Code geschlossen, weil die Messung keinen Rueckbau traegt.
- roderik-5jm: ohne Code geschlossen, weil die Annahme widerlegt ist: Abfragen
  ueberleben eine Navigation in wand rc.4. Vier Browser-Tests hinter dem Gate
  bleiben im Baum. Beleg docs/notes/2026-11-16-js-helper-probe.md.
- Neu angelegt: roderik-njp (rebound unter gestoertem Kontext messen),
  roderik-stw (unbekanntes Subkommando startet einen Browser und laedt das
  Wort als URL).

Naechster Schritt: roderik-njp, danach eine Entscheidung ueber eine etwaige
Vereinfachung der rebound-Logik auf Basis dieser Zahl.

---

Fuer eine frische Sitzung. Stand 2026-11-16, Ende Stufe 2. Sprache: Deutsch in
Antworten und Dokumenten, englisch in Code und Kommentaren.

## Auftrag für die nächste Sitzung

Stufe 3 aus docs/plans/2026-11-16-browser-driver-stufenplan.md bearbeiten.
Vier Tickets, Reihenfolge bewusst so:

1. roderik-zto Treiber-Pin sichtbar machen. Zuerst, weil es billig ist und weil
   der Desktop-Chrome mit Version 157 zwei Major über dem Protokoll-Pin 155
   liegt. Bauform: internal/browserdriver/version.go liest die Browserversion,
   loggt einmalig, wenn sie außerhalb des Support-Fensters liegt, dazu
   docs/notes/browser-driver-pins.md mit der Upgrade-Routine.
2. roderik-4jy rebound-Fälle messen. Zähler für Rebind-Versuche und -Erfolge,
   Unit-Test ohne Chrome, danach ein echter Playbook-Lauf. Ohne diese Zahl wird
   nichts umgebaut.
3. roderik-5ad rebound-Logik vereinfachen, aber nur Pfade entfernen, die die
   Messung als nie eintretend zeigt.
4. roderik-5jm JS-Helper-Injektion entschärfen. cmd/query_helpers.go nutzt
   heute Eval(...).ByObject(); Ziel ist Runtime.evaluate mit objectId, ohne
   functions.selectable.

Tickettexte lesen mit: bd show <id> --no-daemon

## Zustand

- Stufe 1 und 2 sind abgeschlossen, alles committet. HEAD ist f5a721f.
- go-rod und go-rod/stealth sind vollständig aus go.mod und go.sum entfernt,
  aktiv ist github.com/headlesslab/wand v0.1.0-rc.4 plus lazyjson v0.1.0.
- Der Treiber ist hinter internal/browserdriver gekapselt (Typalias-Adapter,
  Launch, Attach, LookPath, NewPage, Navigate). Ein Import-Guard
  (internal/browserdriver/imports_test.go) verbietet direkte Treiberimporte;
  lib/proto und lib/input sind als CDP-Konstanten ausgenommen.
- internal/drivererr klassifiziert transiente Treiberfehler an einer Stelle,
  mit alter rod- und neuer wand-Wortwahl.
- Nicht committet in der Arbeitskopie: learnings.txt (fremde Änderung, bitte
  nicht mitstagen) und der Build-Artefakt-Binary roderik_wand (gitignored über
  das Muster roderik*).

## Verweise statt Wiederholung

- Plan und Ticketkette: docs/plans/2026-11-16-browser-driver-stufenplan.md
- Fortschrittsanker: docs/plans/2026-11-16-browser-driver-stufenplan-progress.md
  (nach jeder Aufgabe fortschreiben, mit Build-Status und nächstem Task)
- Kopplungsmessung vorher/nachher: docs/notes/2026-11-16-rod-kopplung.md
- Desktop-Anhang an echtem Chrome: docs/notes/2026-11-16-desktop-attach-wand.md
- Navigations-Semantik, gemessen: docs/notes/2026-11-16-navigate-semantik.md
- Abnahme Stufe 2 am Messenger: docs/notes/2026-11-16-abnahme-stufe2-messenger.md

## Arbeitsregeln dieses Repos

- TDD: jeder Code-Task beginnt mit einem fehlschlagenden Test. Danach
  bd create beziehungsweise bd update, am Ende bd close mit Begründung.
- Vor jedem Commit: bd export -o .beads/issues.jsonl --no-daemon und die Datei
  mitstagen.
- Commit-Betreff kurz und imperativ, Ticket-ID im Body.
- Fortschrittsdatei neben dem Plan nach jeder Aufgabe fortschreiben.
- Kein push, kein pull ohne ausdrückliche Ansage.

## Befehle

```
cd /root/roderik
export GOCACHE=$(pwd)/.cache/go-build GOMODCACHE=$(pwd)/.cache/go-mod

go build ./...
go vet ./...
TMPDIR=/tmp go test ./...          # TMPDIR kurz halten, siehe Fallen
./scripts/browser-smoke.sh          # sechs Pfade, braucht Chromium
```

## Fallen, die schon Geld gekostet haben

- TMPDIR: internal/agent/client bindet Unix-Sockets. Unter dem langen
  Scratch-Pfad scheitert bind mit "invalid argument" und sieht wie ein
  Produktfehler aus. Immer TMPDIR=/tmp setzen.
- rods/wand Launcher panikt bei einem Flag-Namen mit "=". Im Adapter deshalb
  Name/Wert-Paare, nie "user-data-dir=/pfad" als ein String.
- Timeout-Klone: page.Timeout(x) legt eine Deadline in den Kontext, die
  Seite wird gecacht. Nach Gebrauch CancelTimeout() oder die Seite mit
  frischem Kontext zurückgeben, sonst stirbt später jeder Aufruf.
- wand meldet Navigationsfehler typisiert: "Inspected target navigated or
  closed", "Execution context was destroyed.", "Cannot find context with
  specified id". Diese Texte stehen in internal/drivererr; neue Treiberfehler
  dort ergänzen, nicht in eine fünfte Kopie schreiben.
- Refs werden nach jedem Klick ungültig. Frischer snapshot vor dem nächsten
  Klickref ist normal, kein Fehler.
- SSRF-Guard blockt file:// und 127.0.0.1 im open-Befehl. Lokale Proben laufen
  im Test über httptest, nicht über die CLI.
- bd meldet "Database out of sync with JSONL" nach Exporten: bd sync
  --import-only --no-daemon ausführen.
- BusyBox-grep in dieser Umgebung kennt kein --include; für Suche
  search_files benutzen.
- pkill -f mit einem Muster, das in der eigenen Kommandozeile steht, killt die
  eigene Shell. Prozess besser über pgrep/awk und kill per PID beenden.

## Desktop-Chrome benutzen, ohne Martins Tabs zu stören

Chrome läuft dauerhaft auf Port 9333 mit dem Profil
C:\temp\chrome-debug-profile, oft mit dem Messenger-Tab. Der Daemon der
Session mcp-desktop läuft mit dem alten rod-Binary und wird nicht angefasst.

Eigene Session mit dem neuen Binary:

```
./roderik_wand agent-daemon --session <name> --desktop \
  --profile "C:\\temp\\chrome-debug-profile"
# vorher: RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT=9333
#         RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1

./roderik_wand agent-client --session <name> evaluate "location.href"
```

Regeln dabei: kein open auf fremde Ziele (das navigiert den gebundenen Tab
weg), zustandsändernde Klicks vermeiden, am Ende die eigene Session per PID
beenden und prüfen, dass Chrome und die Seitenzahl unverändert sind
(curl http://127.0.0.1:9333/json/list).

## Skills, die die nächste Sitzung laden sollte

- roderik-architecture (Codebase-Überblick, bevor du Struktur änderst)
- test-driven-development (Pflicht für alle vier Tickets)
- bd-ticket-workflow (Ticket-/Commit-Reihenfolge dieses Repos)
- roderik-interactive-browser (Desktop-Daemon, Fenster, Attach-Fallen)
- writing-plans, falls du die Reihenfolge in Stufe 3 ändern willst

## Grenzen des bisherigen Belegs

- Navigations-Semantik und Smoke-Suite sind gegen Linux-Chromium gemessen, der
  Desktop-Anhang gegen Chrome 157 auf Windows. Der Pin von wand liegt bei 155.
- Maus-Klick und fill im Desktop-Modus sind nicht als eigener Testfall
  abgedeckt (nur headless in der Smoke-Suite und ein manueller Klick auf den
  Messenger).
- Ein Flake ist bekannt und in docs/notes/2026-11-16-navigate-semantik.md
  notiert: TestNavigateSemantics war unter paralleler Last einmal rot.

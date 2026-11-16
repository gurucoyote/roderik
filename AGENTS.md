# Repository Guidelines

Roderik steuert Chrome über das DevTools-Protokoll. Drei Betriebsarten: interaktives
REPL, agent-client/agent-daemon für Agenten, und zwei MCP-Server (headless, desktop).
Zielumgebungen sind Linux mit headless Chromium und Windows mit laufendem Desktop-Chrome,
an das sich der Daemon aus WSL2 anhängt.

## Build und Test

- `go build ./...` kompiliert alles.
- `./cache-and-test.sh` ist der Standardweg: füllt `.cache/go-mod` und `.cache/go-build`,
  fährt `go test ./...`, baut `roderik` und cross-kompiliert `roderik.exe`. Argumente
  gehen an `go test` weiter, z. B. `./cache-and-test.sh ./cmd/...`.
- Ein einzelner Test: `go test ./internal/agent/daemon -run TestSettleAfterAction`.
- Browser-Integrationstests laufen nur mit `RODERIK_RUN_BROWSER_TESTS=1`. Ohne dieses
  Gate werden sie übersprungen und die übrige Suite bleibt grün.
- Windows-Binary allein: `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o roderik.exe .`
- Der Netzzugang der Sandbox ist unzuverlässig, deshalb liegen Modul- und Build-Cache
  im Repo und deshalb ist das Skript der Standard, nicht der nackte `go`-Aufruf.

## Layout

- `cmd/` - Cobra-Kommandos. `cmd/root.go` ist der Einstieg ins Browser-Setup (Profile,
  Launch, Attach, Netzwerk- und Dialog-Events), `cmd/mcp.go` die drei MCP-Server,
  `cmd/repl*.go` das interaktive REPL, `cmd/agent_client.go` der Daemon-Client.
- `internal/agent/daemon/` - die eigentliche Arbeit: Session, Aktionen, Settle, Netzwerk-,
  Console- und Dialog-Capture.
- `internal/agent/client/` - Transport und Fehlerbehandlung des Clients.
- `internal/agent/snapshot/`, `internal/agent/forms/`, `internal/agent/intent/`,
  `internal/markdown/` - Seitenverständnis und Referenzauflösung.
- `internal/desktop/` - Anhängen an Windows-Chrome, Target-Auswahl, Self-Heal.
- `internal/macro/` - goja-Makro-Engine; `internal/ai/` - Chat- und Tool-Schicht.
- `browser/` - Screenshot und PDF; `duckduck/` - API-Helfer ohne Browser.
- `assets/` - Bild- und HTML-Assets für Playbooks und Tests, kein Teil des Binary-Builds.
- `examples/` - eigenes Go-Modul mit rod-Beispielen; nicht Produktivpfad und von
  `go build ./...` im Root nicht erfasst.
- `scripts/` - `scripts/win-roderik-client` für den Aufruf aus Windows,
  `scripts/direct_review.py` für Einzelprüfungen.
- `docs/` - `docs/plans/` für Vorhaben samt Fortschrittsdatei, `docs/notes/` für Befunde,
  dazu die Betriebsdokumente (siehe Browser-Betrieb).
- `test/` - ein Shell-Harness (`test/desktop-reliability-harness.sh`), keine Fixtures.
- `skills/roderik/` - Agent-Skill für Fremd-Clients wie Codex.
- Profile und Downloads liegen außerhalb des Repos, unter dem Basisverzeichnis aus
  `internal/appdirs` (Vorgabe `~/.roderik/user_data`, überschreibbar per Umgebungsvariable).
  Nichts davon committen.

## Arbeitsweise

Jede Änderung läuft in dieser Reihenfolge, kein Schritt ist optional.

1. Planen: Code lesen, Absicht mit Martin klären. Noch kein Code, keine Delegation.
2. Ticket anlegen, bevor Code entsteht - der Tracker ist real:
   `bd create --title "..." --body-file <pfad> --type task --priority 2 --no-daemon`.
   Präfix `roderik-`, Ablage in `.beads`. Das Body-File trägt Ziel, Bauform, Abnahme und
   Grenzen; ein Ticket, das nur auf ein Dokument zeigt, ist beim Lesen leer.
3. Reihenfolge verdrahten: `bd dep add <abhängiges-ticket> <blocker>`.
4. Zerlegen: Aufgaben von 2 bis 5 Minuten, eine Sache pro Aufgabe, Blätter zuerst.
   Delegation nach Skill `delegate-agent-loop`: voller Kontext pro Kind, danach prüft ein
   getrenntes Kind erst die Spec, dann die Qualität.
5. Test zuerst: RED, GREEN, REFACTOR (Skill `test-driven-development`).
6. Commit pro Aufgabe, kurzer imperativer Betreff, Kennung in der Nachricht.
7. Vor dem Commit `bd export -o .beads/issues.jsonl` laufen lassen und die Datei mitstagen,
   sonst bleibt der Ticketstand in der lokalen Datenbank und reist nicht mit.
8. Fortschritt nach jeder Aufgabe in einer Fortschrittsdatei neben dem Plan in
   `docs/plans/` (gleicher Name plus Suffix `-progress`), mit Build-Status und nächstem
   Task. Das ist der Anker nach einem Abbruch.

Remote-Git-Operationen (push, pull, fetch) nur auf ausdrückliche Ansage. Es gibt keinen
PR-Workflow mit Vorlage; committet wird lokal.

## Tests

- Standardbibliothek `testing`, `_test.go` neben der Quelle.
- Namen als `Test<Verhalten>`, z. B. `TestPrepareBrowserFallback`.
- Browserprofile in `t.TempDir()`, nie im echten Profilverzeichnis.
- Tests, die Unix-Sockets binden (`internal/agent/client`), brauchen ein kurzes
  `TMPDIR=/tmp`. Unter dem langen Scratch-Verzeichnis scheitert `bind` mit
  "invalid argument", und das sieht wie ein Produktfehler aus.
- Beobachtete Flakes mit Reproduktionsbefehl in `docs/` festhalten.
- Was ein Test beweisen soll, steht im Ticket: Unit-Test ohne Chrome, Integrationstest
  hinter dem Gate, oder Probe am echten Playbook.

## Stil

- gofmt, Tabs, idiomatisches Go.
- Bezeichner beschreibend (`PrepareBrowser`, `LoadURL`), Helfer paketlokal.
- Logzeilen mit Subsystem-Präfix, z. B. `[MCP] shutdown requested`.
- Kommentare erklären Absicht, nicht Syntax.

## Browser-Betrieb

- Zwei Backends: headless Chromium auf Linux (`roderik`, `roderik mcp-headless`) und
  Desktop-Chrome auf Windows (`roderik.exe --desktop <url>`, `roderik.exe mcp-desktop`).
  Das native Binary auf Windows umgeht die WSL-Firewall. Der Kompatibilitätsbefehl
  `roderik mcp` startet den headless Server; Backend-Overrides gehören nicht dazu.
- Profile liegen unter `user_data` im Appdir-Basisverzeichnis. Ist das Profil gesperrt,
  weicht der Launcher auf ein Wegwerf-Profil aus, dessen Verzeichnis im Deferred-Cleanup
  entfernt wird. `--profile` wählt ein Profil (ohne Angabe fragt es interaktiv),
  `--profile-title` setzt den Fenstertitel.
- Der Anhang an Desktop-Chrome läuft über den Debug-Port 9222. Nach jeder Navigation setzt
  der Hook das aktive Element zurück, damit `search`, `elem` und `click` dem Desktop-Browser
  folgen.
- `type` nimmt mehrere Wörter und entfernt umschließende Quotes. Hängt natives Tippen oder
  Klicken, wiederholt die CLI die Aktion in Seitenscript (Input-Events, `href`-Navigation),
  damit die Sitzung bedienbar bleibt.
- Auf `network idle` warten nur Seiten, die das aushalten: kein `MustWaitIdle` gegen
  langlebige Seiten, sonst `context deadline exceeded`.
- Betrieb und Fehlersuche: `docs/mcp-troubleshooting.md`. Playbooks (Messenger-DOM,
  Voice-Capture, Desktop-Upload): `docs/mcp-playbooks.md`. WSL-Altbestand:
  `docs/wsl-windows-legacy.md`. Profilverwaltung: `docs/profile-management-plan.md`.
  Bot-Signale beim Attach: `docs/desktop-attach-debug-port-and-bot-signals.md`.
- Messenger-Komplettdump mit Text und Audio: `docs/messenger-conversation-export.md`,
  dazu der Hermes-Skill `messenger-chat-export`.

## Sprache

- Diese Regel gilt für CODE: Bezeichner, Funktionsnamen, Schalter, Fehlermeldungen, alles
  was das Programm auf stdout und stderr ausgibt, und Code-Kommentare sind englisch.
- Fortschritts- und Lernnotizen (progress.txt, learnings.txt) gelten als
  Code-Dokumentation und sind englisch. Bestehende Einträge dürfen bleiben.
- INHALTE bleiben in ihrer Sprache, in der Regel Deutsch: Storys, Kanon,
  Coaching-Material, Bazaarat-Texte, Notizen, Design- und Plandokumente.
- Commit-Nachrichten dürfen deutsch bleiben.

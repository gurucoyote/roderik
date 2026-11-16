# Browser-Treiber: Entkopplung, wand-Umzug, Altlasten

> **For Hermes:** Diesen Plan mit delegate-agent-loop skill taskweise umsetzen.
> Fortschritt gehört laufend nach `docs/plans/2026-11-16-browser-driver-stufenplan-progress.md`.

**Goal:** Roderik von der rod-Bindung lösen, auf den gepflegten Fork wand umziehen und
die zwei verbliebenen Reibungspunkte (rebound-Logik, JS-Helper-Injektion) messbar abbauen.

**Architecture:** Stufe 1 kapselt die rod-Oberfläche in genau einem Paket
(`internal/browserdriver`) über Typaliase, damit der Treiber an einer Stelle wählbar wird.
Stufe 2 tauscht dort den Import auf wand und zieht die vier bekannten Verhaltensänderungen
nach. Stufe 3 räumt die Reibung auf, die beide Bibliotheken gleich schlecht lösen, und
braucht dafür zuerst Messungen.

**Tech Stack:** Go 1.25, go-rod v0.116.2 (heute), wand v0.1.0-rc.4 (Ziel),
Chrome/Chromium über CDP, bestehende Testgates der Repo-Konvention.

**TDD-Pflicht:** Jeder Task, der Code erzeugt, beginnt mit einem fehlschlagenden Test.
Ausnahme sind reine Umbenennungs-Tasks; dort ist der Test der Kompilierlauf plus die
Smoke-Suite.

---

## Ausgangslage (gemessen am 2026-11-16)

- 22 Produktivdateien importieren go-rod, dazu 24 Testdateien.
- 91 verschiedene proto-Symbole, 295 proto-Referenzen, rund 80 CDP-Aufrufe.
- 92 Signaturzeilen tragen einen `*rod.`-Typ.
- 10 `EachEvent`-Abos, 23 Aufrufe von `Element()` mit Retry-Semantik.
- rund 40 Erwähnungen von `rebound` in `internal/agent/daemon/daemon.go`.
- 7 Stellen fangen `context deadline exceeded` als rod-Eigenheit ab.
- Probe-Umzug im Scratch: Import-Tausch, gson auf lazyjson, stealth ersetzt ->
  `go build ./...` fehlerfrei, `go vet` sauber, binary startet. Der Umstieg ist
  mechanisch, nicht architektonisch.

## Stufe 1: Entkoppeln

Ziel: genau ein Paket kennt den Treiber. Kein Verhaltenswechsel, keine neuen Interfaces
über die ganze Codebasis.

Bewusst nur Typaliase und drei Funktionen. Ein echtes Interface-Fassade über alle
25 Page- und 18 Element-Methoden wäre eine Neuimplementierung von rod mit
zusätzlichem Risiko und null Nutzen für den wand-Umzug, weil wand API-gleich ist.
Sie kommt nur, wenn wir je einen eigenen CDP-Transport bauen (siehe YAGNI).

### Task 1.1: Messung festschreiben

**Objective:** Die Ausgangslage als reproduzierbares Dokument sichern.

- Create: `docs/notes/2026-11-16-rod-kopplung.md`
- Inhalt: die sieben Zählkommandos aus diesem Plan mit ihren heutigen Zahlen.

**Step 1:** Datei schreiben, Kommandos aufnehmen.
**Step 2:** Kommandos erneut laufen lassen, Zahlen gegenprüfen.
**Step 3:** Commit `docs: record rod coupling baseline`.

### Task 1.2: Import-Guard als Test (RED)

**Objective:** Ein Test, der verbietet, dass go-rod außerhalb des Adapterpakets
importiert wird. Er schlägt zuerst fehl, weil es das Paket noch nicht gibt.

- Create: `internal/browserdriver/imports_test.go`

```go
package browserdriver_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoDirectRodImports(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".cache", ".modcache", "user_data", "examples", "browserdriver":
				if d.Name() == "browserdriver" && filepath.Dir(path) == filepath.Join(root, "internal") {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if parseErr != nil {
			return nil
		}
		for _, imp := range f.Imports {
			if strings.Contains(imp.Path.Value, "go-rod") {
				b, _ := filepath.Rel(root, path)
				t.Errorf("%s imports go-rod directly; use internal/browserdriver", b)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
```

**Step 1:** Test anlegen, `./cache-and-test.sh` laufen lassen.
**Expected:** FAIL mit einer Liste der 22 Dateien.
**Step 2:** Commit `test: guard against direct go-rod imports`.

### Task 1.3: Adapterpaket anlegen (GREEN)

**Objective:** Der Guard-Test wird grün, weil die Typen nur noch hier importiert werden.

- Create: `internal/browserdriver/driver.go`

```go
package browserdriver

import (
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/go-rod/stealth"
)

type Browser = rod.Browser
type Page = rod.Page
type Element = rod.Element
type Pages = rod.Pages
type Mouse = rod.Mouse
type Keyboard = rod.Keyboard

// Re-exported data types so call sites need no second import path.
type TargetInfo = proto.TargetTargetInfo
type TargetID = proto.TargetTargetID
type SessionID = proto.TargetSessionID
type Point = proto.Point

type LaunchOptions struct {
	Bin             string
	UserDataDir     string
	Headless        bool
	IgnoreCertError bool
	// ExtraArgs are appended verbatim.
	ExtraArgs []string
}

// Launch starts a browser process and connects to it.
func Launch(opts LaunchOptions) (*Browser, error) { /* moved from cmd.PrepareBrowser */ }

// Attach connects to an already running browser over its CDP websocket.
func Attach(wsURL string) (*Browser, error) { return rod.New().ControlURL(wsURL).NoDefaultDevice().Connect() }

// NewPage creates a blank page, optionally with the stealth patch applied.
func NewPage(b *Browser, withStealth bool) (*Page, error) { ... }

// LookPath reports a locally installed browser binary.
func LookPath() (string, bool) { return launcher.LookPath() }
```

**Step 1:** Paket plus Tests für `LaunchOptions`-Normalisierung (ExtraArgs leer,
Headless-Default) schreiben. `go test ./internal/browserdriver` -> PASS.
**Step 2:** Commit `feat: add browserdriver adapter package`.

### Task 1.4: Call-Sites umstellen, Paket für Paket

**Objective:** Kein Produktivcode importiert go-rod direkt; Verhalten unverändert.

Reihenfolge nach Abhängigkeiten (jeweils build + betroffene Tests grün):

1. `browser/capture.go`, `internal/markdown/ax.go` (Blätter)
2. `internal/agent/snapshot/*` (`snapshot.go`, `probe.go`)
3. `internal/agent/daemon/{settle,console,dialog,network}.go`
4. `internal/agent/daemon/daemon.go`
5. `internal/desktop/desktop.go` (Attach, Target-Listen, Self-Heal)
6. `cmd/{root,repl,repl_handlers,navigate,interact,ai_handlers,mcp_*}.go`

Je Paket: Import auf `browserdriver` umstellen, `rod.X` durch `browserdriver.X`
ersetzen, Signaturen mitziehen, `go build ./...` und `go vet ./...` grün.

**Step 1:** pro Paket umstellen und bauen.
**Step 2:** nach jedem Paket ein Commit `refactor: route <pkg> through browserdriver`.
**Step 3:** Am Ende `go test ./internal/browserdriver -run TestNoDirectRodImports` -> PASS.

### Task 1.5: Smoke-Suite als Abnahme-Werkzeug

**Objective:** Ein Kommando, das die fünf Kernpfade gegen echtes Chrome fährt, damit
Stufe 2 eine belastbare Vorher-Nachher-Probe hat.

- Create: `internal/agent/daemon/browser_smoke_test.go`
- Create: `scripts/browser-smoke.sh`
- Gate wie im Repo üblich: `RODERIK_RUN_BROWSER_TESTS=1`.

Die fünf Pfade, je ein Testfall:

1. Navigate auf eine data:-URL, Snapshot enthält die erwarteten Rollen.
2. Click auf einen Button, danach Zustand geändert.
3. Fill in ein Input, Wert im Snapshot sichtbar.
4. Screenshot und PDF liefern nicht-leere Bytes mit korrektem Header.
5. Netzwerk-Log erfasst einen Request der Testseite.

**Step 1:** Testdatei schreiben, ohne Gate laufen lassen -> alle skipped.
**Step 2:** mit `RODERIK_RUN_BROWSER_TESTS=1 ./scripts/browser-smoke.sh` -> 5 PASS.
**Step 3:** Commit `test: add browser smoke suite`.

---

## Stufe 2: Umzug auf wand

Ziel: `go.mod` zeigt auf wand, alle vier bekannten Verhaltensänderungen sind geprüft,
die Smoke-Suite ist grün.

### Task 2.1: Pin festlegen und Importe tauschen

- Modify: `go.mod`, `go.sum`
- Modify: `internal/browserdriver/driver.go` (Import auf wand, Alias `rod` bleibt,
  damit der Rest der Datei unverändert liest)
- Modify: alle Dateien, die `lib/proto` importieren (12)
- Modify: drei Testdateien mit `gson` (Alias `gson` auf lazyjson behalten)

```
go mod edit -droprequire=github.com/go-rod/rod -droprequire=github.com/go-rod/stealth
go mod edit -require=github.com/headlesslab/wand@v0.1.0-rc.4
go mod tidy
```

**Step 1:** `go build ./...` -> PASS erwartet.
**Step 2:** `go vet ./...` -> PASS erwartet.
**Step 3:** Commit `build: switch CDP driver to headlesslab/wand v0.1.0-rc.4`.

### Task 2.2: Default-Device und Desktop-Attach absichern

**Objective:** Der Fehler, der uns real getroffen hat (falscher Mac-UA auf Windows),
darf nicht zurückkommen.

- Modify: `internal/browserdriver/driver.go` (Attach nutzt `NoDefaultDevice`)
- Modify: `internal/desktop/desktop.go` (Aufruf auf Adapter umstellen)
- Test: `internal/desktop/attach_device_test.go` gegen echtes Chrome, Gate wie oben

Der Test prüft nach dem Attach: `navigator.webdriver` false, User-Agent enthält das
Host-OS und nicht "Macintosh", `devicePixelRatio` entspricht dem echten Fenster.

### Task 2.3: Navigate-Semantik nachziehen

**Objective:** wand kehrt erst nach dem Commit des Dokuments zurück. Unsere Pfade
dürfen weder doppelt warten noch in ein kürzeres Timeout laufen.

- Modify: `cmd/root.go` (`LoadURL`), `internal/agent/daemon/daemon.go:1100-1135`
- Test: `cmd/loadurl_test.go`, `internal/agent/daemon/navigate_commit_test.go`

Testfälle: einfache Navigation, Redirect-Kette, Navigation auf ein PDF (Download,
kein Commit), Navigation mit knappem Timeout. Erwartung: kein zweiter `WaitLoad`,
Timeout-Fehler wird als solcher gemeldet.

### Task 2.4: stealth ersetzen oder Flag entfernen

**Objective:** Entscheidung ausführen, nicht offen lassen.

- Wenn behalten: `internal/browserdriver/stealth.go` mit eigenem Patch-Skript
  (navigator.webdriver, chrome-Objekt, plugins) per `Page.EvalOnNewDocument`.
- Wenn aufgeben: Flag `--stealth` aus `cmd/root.go` entfernen, Doku anpassen.

- Test: `internal/browserdriver/stealth_test.go`, prüft `navigator.webdriver` und
  die UA-Strings auf einer data:-URL. Ohne Flag: Werte unverändert.

Vorentscheidung im Ticket treffen, nicht im Code.

### Task 2.5: Fehler- und Retry-Matching prüfen

**Objective:** wand liefert für abgebrochene Kontexte andere Fehlerobjekte und
plattformgleich `io.EOF`.

- Modify: `cmd/mcp_runtime.go`, `internal/desktop/desktop.go`,
  `internal/agent/daemon/daemon.go`, `internal/agent/client/client.go`
- Test: `internal/agent/daemon/rebind_errors_test.go`

Fälle: Seite während Eval geschlossen, Navigation während Eval, Verbindung hart
geschlossen. Erwartung: jede Stelle erkennt den Fehler über `errors.Is`, nicht über
Stringvergleich. Die sieben `context deadline exceeded`-Stellen werden auf
`errors.Is(err, context.DeadlineExceeded)` umgestellt, wo das möglich ist.

### Task 2.6: Abnahme Stufe 2

- `./scripts/browser-smoke.sh` -> 5 PASS
- Messenger-Playbook: Thread laden, letzte Nachricht lesen, ein Audio-Clip als
  Metadaten erfassen (kein Download).
- bahn.de-Playbook: Formular ausfüllen bis zur Verfügbarkeitsliste.
- `AGENTS.md`: Abschnitt zum Treiber um einen Satz ergänzen (wand-Pin, Adapterpaket).

---

## Stufe 3: Altlasten

Ziel: die zwei Reibungspunkte, die rod und wand gemeinsam haben, werden messbar kleiner.

### Task 3.1: rebound messen

- `internal/agent/daemon/rebound_metric.go`: Zähler für Rebind-Versuche und -Erfolge,
  ausgegeben über die bestehende Log-Zeile.
- Test: Unit-Test mit gefälschter Seite, die beim ersten Zugriff einen
  `ErrCtxDestroyed` liefert.
- Ergebnis: eine Zahl pro Woche echter Nutzung, nicht pro Testlauf.

Ohne diese Zahl wird nichts an der rebound-Logik umgebaut.

### Task 3.2: rebound vereinfachen, soweit die Messung trägt

- Nur die Fälle entfernen, die die Messung als nie eintretend zeigt.
- Test: die bestehenden rebound-Tests in `daemon.go`-Umfeld bleiben grün.

### Task 3.3: JS-Helper-Injektion entschärfen

- `cmd/query_helpers.go` nutzt `rod.Eval(...).ByObject()`, das hängt am Helper-Bundle.
- Ziel: eigener Query-Pfad über `Runtime.evaluate` mit `objectId`-Handles, ohne
  `functions.selectable`.
- Test: `cmd/query_helpers_test.go` gegen Seite mit Shadow-Root und ohne.

### Task 3.4: Pin-Politik

- `internal/browserdriver/version.go`: beim Start die Chrome-Version lesen und
  einmalig loggen, wenn sie außerhalb des wand-Support-Fensters liegt.
- Doku: `docs/notes/browser-driver-pins.md` mit Upgrade-Routine
  (wand-Tag prüfen, Support-Fenster, Smoke-Suite).

---

## Abhängigkeiten

```
1.1 Messung ─┬─> 1.2 Guard ─> 1.3 Adapter ─> 1.4 Umstellung ─┬─> 2.1 Import-Tausch
1.5 Smoke ───┘                                               │
                                                             ├─> 2.2 Device/Attach
                                                             ├─> 2.3 Navigate
                                                             ├─> 2.4 stealth
                                                             └─> 2.5 Fehler-Matching
                                                                  alle vier -> 2.6 Abnahme
2.6 ─┬─> 3.1 rebound messen ─> 3.2 rebound bauen
     ├─> 3.3 Helper
     └─> 3.4 Pin-Politik
```

## YAGNI (ausdrücklich nicht in diesem Plan)

- Keine Interface-Fassade über alle Page- und Element-Methoden. Sie wäre eine
  rod-Neuimplementierung und bringt für den wand-Umzug nichts.
- Kein eigener CDP-Transport, keine eigene Proto-Generierung.
- Kein Umbau der Session-Architektur (Client/Daemon-Protokoll bleibt unberührt).
- Keine Änderung an MCP-Oberfläche oder Makro-Globals.
- Kein Umstieg auf ein anderes Test-Framework.

## Tickets

Epic: roderik-9rv

Stufe 1
- roderik-0l8: 1.1 Messung festschreiben (startklar)
- roderik-o7w: 1.2 Import-Guard (TDD rot, startklar)
- roderik-6ja: 1.5 Smoke-Suite (startklar)
- roderik-zn1: 1.3 Adapterpaket, blockiert durch o7w
- roderik-2gt: 1.4 Call-Sites, blockiert durch zn1

Stufe 2
- roderik-xie: 2.1 Import-Tausch, blockiert durch 2gt und 6ja
- roderik-p8o: 2.2 Device und Attach, blockiert durch xie
- roderik-4qv: 2.3 Navigate, blockiert durch xie
- roderik-jw6: 2.4 stealth, blockiert durch xie
- roderik-y55: 2.5 Fehler-Matching, blockiert durch xie
- roderik-w00: 2.6 Abnahme, blockiert durch p8o, 4qv, jw6, y55

Stufe 3
- roderik-4jy: 3.1 rebound messen, blockiert durch w00
- roderik-5ad: 3.2 rebound bauen, blockiert durch 4jy
- roderik-5jm: 3.3 Helper, blockiert durch w00
- roderik-zto: 3.4 Pin-Politik, blockiert durch w00

## Risiken

- wand ist 0.1.0-rc.4 ohne API-Zusage, Bus-Faktor 1, Release pro Chrome-Milestone.
  Gegenmittel: Adapterpaket macht den Rückweg zu rod zu einer Änderung in einer Datei.
- Die geplante API-Modernisierung von wand bricht später erneut. Gegenmittel: dieselbe
  Kapselung, dann trifft es nur den Adapter.
- Navigate- und Fehlersemantik ändern sich ohne Compilerfehler. Gegenmittel: 2.3 und
  2.5 mit eigenen Tests, nicht nur Smoke.
- Alpine-Chromium hängt bei `Target.createTarget` (wand-Doku, rod #1114). Betrifft
  unsere Podman-Läufe; im Ticket 2.6 mitprüfen.

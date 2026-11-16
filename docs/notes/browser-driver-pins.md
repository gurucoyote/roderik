# Treiber-Pin und Support-Fenster

Stand: 2026-11-16. Gilt für `github.com/headlesslab/wand` in `go.mod`.

## Was der Pin ist

wand generiert seine Protokoll-Schicht aus einem Stand von
devtools-protocol, der zu genau einer Chrome-Version gehört, dem Target
Chrome. Diese Version steht in `lib/launcher/pins/pins.go` als
`pins.ChromeVersion` und ist die einzige Wahrheit im Modul.

Aktuell: `155.0.8059.84` (Chrome for Testing Stable), Protokoll-Roll
`v0.0.1696802`, Chromium-Position `1697595`.

Support-Fenster: der Pin und die drei stabilen Milestones davor, heute also
Chrome 152 bis 155. Das Fenster steht in der README der Bibliothek und wird
von uns in `internal/browserdriver/version.go` aus dem Pin abgeleitet
(`supportWindowMilestones = 3`), damit es nicht doppelt gepflegt wird.

wand selbst lehnt keinen Browser ab (ADR-0005 der Bibliothek). Es loggt eine
eigene Zeile, wenn die Major-Version vom Pin abweicht; wir loggen zusätzlich
mit `[driver]`, sobald die Version außerhalb des Fensters liegt - also auch
bei 152 bis 154, wo wand schweigt.

## Was der Lauf zeigt

`internal/browserdriver.CheckVersion` liest nach `Connect` einmal
`Browser.getVersion` und gibt höchstens eine Zeile aus:

```
[driver] browser is Chrome/144.0.7559.132, driver pin is Chrome/155.0.8059.84 (support window 152..155): another major version, outside what the driver is tested on
```

Messung 2026-11-16, eigene Daemon-Session gegen das lokale Alpine-Chromium:

```
./roderik agent-daemon --session pintest        # Hintergrund
./roderik agent-client --session pintest open https://example.com
```

Ergebnis: genau eine `[driver]`-Zeile im Daemon-Log, `document.title` danach
`Example Domain`. Kein Abbruch, kein zweiter Versuch.

Bekannte Doppelung: wand schreibt bei abweichender Major-Version seine eigene
Zeile (`[wand] the browser is ... the Target Chrome is ...`). Beide Zeilen
zusammen sind beim Start zwei Zeilen für denselben Befund. Bewusst so
gelassen: unsere Zeile nennt zusätzlich das Fenster, wand dürfte in anderen
Fällen mehr sagen. Wer es auf eine Zeile drücken will, setzt in
`Launch`/`Attach` einen eigenen Logger über `Browser.Logger` - dann aber
prüfen, was die Bibliothek sonst noch loggt.

Der lokale Stand ist damit selbst außerhalb des Fensters: Alpine-Chromium 144,
Pin 155. Die Smoke-Suite läuft also auf einem Browser, den die Bibliothek
nicht testet. Für Randdomänen ist das ein Risiko, siehe roderik-zto.

## Upgrade-Routine

Reihenfolge, die ein Agent ohne Vorwissen fahren kann:

1. Neuen Tag prüfen, ohne zu installieren:
   `go list -m -versions github.com/headlesslab/wand`
2. Release-Notes und README des Zieltags lesen: steht dort ein neues
   `Support window` und eine neue `ChromeVersion`? Die beiden Zahlen sind der
   Grund für das Upgrade.
3. Pin im Modul anheben: `go get github.com/headlesslab/wand@<tag>`, danach
   `go mod tidy`.
4. Prüfen, dass der Support-Fenster-Abstand weiter drei Milestones ist
   (`supportWindowMilestones` in `internal/browserdriver/version.go`). Wenn
   die Bibliothek das Fenster anders definiert, hier nachziehen und den
   Kommentar dort anpassen.
5. `./cache-and-test.sh` - Build, `go vet`, Unit-Tests.
6. `./scripts/browser-smoke.sh` - sechs Pfade gegen das lokale Chromium. Ein
   Pfad, der nur wegen einer neuen Protokoll-Version bricht, gehört in
   `internal/drivererr` nachgetragen, nicht in den Aufrufer.
7. `RODERIK_RUN_BROWSER_TESTS=1 go test ./...` für die Integrationstests.
8. Echte Probe: Messung aus dem Abschnitt oben wiederholen und die
   `[driver]`-Zeile im Daemon-Log prüfen. Steht dort noch eine Warnung, ist
   der lokale Browser älter oder neuer als das Fenster - dann entweder
   Browser heben oder Pin heben, nicht beides ignorieren.
9. Diesen Text nachziehen: Pin, Protokoll-Roll, Fenster, Datum der Messung.

Kein Rückfall auf eine ältere wand-Version ohne Eintrag hier: die
Protokoll-Schicht ist generiert, ein Downgrade ändert die Drahttypen.

## Desktop-Chrome

Der Desktop-Anhang läuft gegen Chrome 157 auf Windows, zwei Milestones über
dem Pin. Beim Attach erscheint deshalb dieselbe `[driver]`-Zeile. Die im
Desktop-Test benutzten Domänen verhalten sich unverändert; belegt in
`docs/notes/2026-11-16-desktop-attach-wand.md`. Solange der Pin 155 ist, gilt
das nur für die geprüften Pfade, nicht als Zusage für alle Domänen.

## Lokales Chromium unter dem Fenster (Entscheidung 2026-11-16)

Das geprüfte lokale Chromium ist 144, der Pin ist 155, das Fenster 152 bis 155.
Damit läuft die Smoke-Suite auf einem Browser, den die Bibliothek nicht testet.

Bewusste Entscheidung: so lassen, nicht anheben. Ein Upgrade auf Alpine 3.16
ist ein eigenes Risiko, und der Fall, der wirklich zählt, ist der Desktop-Anhang
an Chrome 157, also über dem Pin statt vier Milestones darunter. Ein Linux-
Chromium-Upgrade bekommt ein eigenes Ticket, wenn einer der Tests dabei
auffällig wird; bis dahin ist dieser Absatz der Beleg, dass es gesehen wurde.

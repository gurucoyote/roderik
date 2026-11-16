# Navigations-Semantik von wand, gemessen

Stand: 2026-11-16, Ticket roderik-4qv. Gemessen an Chrome 157 mit wand
v0.1.0-rc.4, Testdatei internal/agent/daemon/navigate_semantics_test.go.

## Was die Plan-Annahme war und was stimmt

Der Plan sagte: wand kehrt erst zurück, wenn das Dokument committed ist, also
kann der zweite WaitLoad überall weg. Drei von vier Fällen bestätigen das,
einer nicht.

| Fall | Ergebnis |
|---|---|
| einfache Navigation | Navigate kehrt nach dem Commit zurück, `document.title` ist sofort die neue Seite (38 bis 71 ms). Kein zweites WaitLoad nötig. |
| Redirect-Kette | grenzwertig: in einem Lauf stand direkt nach Navigate schon /final, im anderen noch /redirect. Der Commit betrifft den ersten Treffer, nicht das Ende der Kette. |
| Ziel wird Download | wand meldet selbst "navigation failed: the navigation turned into a download" nach etwa 18 ms. Kein Hänger. |
| knapper Timeout | Fehlertext ist ein nacktes "context deadline exceeded", ohne URL und ohne Dauer. |

## Folgen für den Code

- Der WaitLoad bleibt, wo die finale URL gebraucht wird (Redirect-Kette). Ihn
  pauschal zu entfernen wäre eine Regression, deshalb ist die Abnahme-Zeile
  "kein zweiter WaitLoad" im Ticket als zu stark korrigiert.
- Neu: `browserdriver.Navigate(page, url, timeout)` verpackt den Fehler und
  nennt immer Ziel und Wartezeit:
  `navigate to <url> timed out after 501ms: context deadline exceeded`.
  Bei einem Download-Ziel steht dort "failed after ... download", nicht
  "timed out".
- Daemon (handleOpen inklusive beider Rebound-Stellen) und cmd/root.go (LoadURL)
  rufen den Wrapper jetzt, damit dieselbe Formulierung überall gilt.

## Ehemals "Bekannter Flake": Aufräumrennen, nicht Zeitfenster

Zuerst als Zeitfenster-Problem gedeutet (500 ms Timeout, 3 s Download) und
entschärft. Am 2026-11-16 zeigte der Lauf mit `-count=2` die echte Ursache:

```
--- FAIL: TestNavigateSemantics (7.12s)
    testing.go:1369: TempDir RemoveAll cleanup: unlinkat
    /tmp/TestNavigateSemantics.../001/Default: directory not empty
```

Die Zusicherungen waren grün; der Test fiel beim Aufräumen, weil Chromium nach
`Close` noch einen Moment in sein `Default/`-Verzeichnis schreibt und
`t.TempDir()` sofort löscht. Behoben an der Wurzel mit einem gemeinsamen Helfer
`browserProfileDir` (internal/agent/daemon/browser_smoke_test.go,
internal/browserdriver/navigate_aborted_browser_test.go): eigenes Verzeichnis
unter dem Scratch-Verzeichnis, Löschen mit Nachfassen bis zu fünf Sekunden, und
das Verzeichnis wird vor dem Browser registriert, damit `Close` zuerst läuft.

Drei volle Läufe mit `-count=3` danach grün. Die entschärften Zeitfenster
bleiben, sie waren aber nicht die Ursache. Reproduktion des alten Fehlers ist
ohne den Helfer möglich:

```
RODERIK_RUN_BROWSER_TESTS=1 TMPDIR=/tmp go test ./internal/agent/daemon -count=2
```

## Grenzen

- Nur Chromium auf Linux gemessen, nicht Desktop-Chrome. Der Navigationspfad ist
  dort derselbe, ein zweiter Beleg fehlt.
- Ein echter Netzwerk-Timeout gegen eine externe Seite wurde nicht gemessen,
  nur der lokale Langsam-Server.

## Überholte Navigation (roderik-psp)

Gemessen mit dem Stör-Harness aus roderik-njp (echtes Chromium 144, Desktop-
Modus, rohe CDP-Navigation mitten in der Anfrage):

```
open: navigate: navigate to http://127.0.0.1:PORT/slow failed after 342ms:
navigation failed: net::ERR_ABORTED
```

Vorher: `rebound=0/0`, kein Rebind, der Fehler ging an den Aufrufer. In fünf
von fünf Läufen reproduzierbar.

Entscheidung: lokal klassifizieren, nicht global.

- `browserdriver.ErrNavigationInterrupted` markiert diese Navigation, und
  `errors.Is` auf dem Fehler aus `Navigate` sagt es dem Aufrufer.
- `drivererr` bleibt unverändert: dieselbe Meldung entsteht auch, wenn eine
  Seite die Navigation in einen Download umlenkt, und ein Retry würde dann
  eine bewusst gestoppte Aktion wiederholen. Der Test
  `TestOvertakenNavigationStaysOutOfGlobalTransientList` hält das fest.
- `handleOpen` nimmt den Marker nur an der Navigate-Stelle an, dort aber auch
  nur im Desktop-Modus. Danach greift derselbe Rebind-Arm wie bei den übrigen
  transienten Fehlern.

Belege: `TestNavigationErrorMarksOvertakenNavigation` (reine Klassifikation,
rot gesehen mit `interruptedNavigation` als Platzhalter, der immer false gibt),
`TestNavigateOvertakenByNewerNavigationIsMarked` (echter Browser, zwei
Navigationen auf denselben Target) und `TestForcedReboundDuringOpen` (Daemon
erholt sich, `rebound=1/1`, dreimal hintereinander grün).

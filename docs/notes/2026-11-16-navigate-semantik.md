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

## Bekannter Flake

Ein Lauf der vollen Suite parallel meldete TestNavigateSemantics rot, drei
Einzelläufe und zwei weitere volle Läufe danach waren grün. Verdacht: die engen
Zeitfenster (500 ms Timeout, 3 s Download) unter Last. Entschärft auf 1 s
beziehungsweise 5 s, Download-Obergrenze auf 20 s. Reproduktion:

```
RODERIK_RUN_BROWSER_TESTS=1 TMPDIR=/tmp go test ./... -count=3
```

## Grenzen

- Nur Chromium auf Linux gemessen, nicht Desktop-Chrome. Der Navigationspfad ist
  dort derselbe, ein zweiter Beleg fehlt.
- Ein echter Netzwerk-Timeout gegen eine externe Seite wurde nicht gemessen,
  nur der lokale Langsam-Server.

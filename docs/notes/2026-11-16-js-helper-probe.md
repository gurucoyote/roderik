# Probe: JS-Helper nach Navigation (Stufe 3.3)

Datum: 2026-11-16. Ticket: roderik-5jm. Anlass: die Annahme, die
JS-Helper-Injektion verschwinde nach einer Navigation und erzeuge
"functions.selectable is not a function".

## Methode

Echter Browser (Alpine-Chromium 144, headless, ueber browserdriver.Launch),
drei Faelle, jeweils gegen `data:text/html`-Seiten, hinter dem Repo-Gate
`RODERIK_RUN_BROWSER_TESTS=1`:

- `TestQueryElementsOnPlainPage` - zwei Buttons, Abfrage ueber queryElements.
- `TestQueryElementsOnShadowRootPage` - Seite mit offenem Shadow-Root, Abfrage
  ueber queryElements; erwartet wird der Light-DOM-Button, weil
  `document.querySelectorAll` den Shadow-Baum nicht durchquert.
- `TestQueryElementsAfterNavigation` - drei Links, dann Navigation auf eine
  Seite mit einem Link, dann erneute Abfrage ueber denselben Page-Handle.
- `TestReportElementAfterNavigation` - derselbe Ablauf, aber ueber
  `ReportElement`, das den Helper-Pfad der Bibliothek benutzt
  (`el.Elements("*")`, `el.Text()`, `el.Eval`).

## Ergebnis

Alle vier gruen, ohne Code-Aenderung:

```
RODERIK_RUN_BROWSER_TESTS=1 TMPDIR=/tmp go test ./cmd -run 'TestQueryElements|TestReportElement'
ok  roderik/cmd  3.0s (bzw. 1.1s fuer ReportElement)
```

Damit gilt fuer wand v0.1.0-rc.4:

- Die Abfrage ueber `queryElements` ueberlebt eine Navigation.
- Auch der reine Helper-Pfad (`el.Elements`, `el.Text`) ueberlebt sie.
- Eine Seite mit Shadow-Root bricht nichts; das Verhalten ist das von
  `document.querySelectorAll`, also ohne Durchquerung des Shadow-Baums.

## Warum die alte Annahme nicht mehr gilt

"functions.selectable is not a function" ist ein Befund aus der go-rod-Zeit.
wand fuehrt den JS-Kontext pro Ausfuehrungskontext nach
(`jsCtxIDByObjectID`, `getJSCtxID`, `ElementFromObject`) und injiziert den
Helper dort neu; im Baum gibt es heute keine Stelle mehr, die nach einer
Navigation an einem fehlenden Helper scheitert. Die im Repo verbliebenen
Helper-Aufrufe auf Elementen sind: `el.Elements("*")` in `cmd/root.go:1290`
und `el.Text()` an fuenf Stellen (`cmd/root.go:1296`, `cmd/ai.go:544`,
`cmd/repl_handlers.go:413`, `cmd/mcp_navigation.go:273`,
`cmd/mcp_inspect.go:15`).

## Grenzen

- Gemessen gegen Chromium 144, nicht gegen den Desktop-Chrome 157.
- Gemessen auf `data:`-Seiten ohne laufende Frameworks; eine echte
  Messenger-Seite mit staendig wechselnden Frames wurde nicht geprueft.
- Die Probe zeigt: der Fehlerfall tritt auf diesem Pfad nicht auf. Sie zeigt
  nicht, dass es ihn auf einem anderen Pfad (z. B. iframe-Wechsel mit eigenem
  Kontext) nie gibt.

## Folgerung fuer das Ticket

Der Umbau auf `Runtime.evaluate` mit objectId-Handles hat damit keine
Fehlerbeobachtung mehr als Grundlage. Die vier Tests bleiben als
Regressionsschutz im Baum. Wenn der Umbau trotzdem gewollt ist, ist er eine
Entscheidung fuer sauberere Mechanik, nicht die Reparatur eines Fehlers - und
braucht dann eine eigene Begruendung.

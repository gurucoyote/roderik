# Rebound-Messung (Stufe 3.1)

Datum: 2026-11-16. Ticket: roderik-4jy. Vorgaenger: Stufe 2, wand-Umzug.

## Was gemessen wird

Die rebound-Logik in `internal/agent/daemon/daemon.go` ist der einzige Pfad, der
bei einem transienten Treiberfehler die Seitenbindung fallen laesst und eine
frische Seite holt (`reboundDesktopPage`). Bis heute war unbekannt, wie oft das
im Betrieb ueberhaupt passiert - nur deshalb wird in Stufe 3.2 (roderik-5ad)
nichts umgebaut.

Neu: `Session` zaehlt Versuche und Erfolge in `reboundAttempts` /
`reboundSuccesses`, erfasst am einzigen Choke-Point in `reboundDesktopPage`.
Die bestehende Zeile `[AGENT] request end` traegt jetzt am Ende das Delta des
Requests:

```
[AGENT] request end id="..." action="snapshot" ok=true dur=118.049983ms rebound=0/0
```

Format `rebound=Versuche/Erfolge`. Die uebrigen Felder sind unveraendert; das
Feld steht immer da, damit auch eine Null eine Messung ist und nicht eine
fehlende Zeile.

## Zahl aus dem echten Lauf

Session `rebmeasure`, eigene Daemon-Instanz, angehaengt an den laufenden
Desktop-Chrome:

```
RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT=9333
RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1
./roderik agent-daemon --session rebmeasure --desktop \
  --profile "C:\\temp\\chrome-debug-profile"
```

Chrome 157.0.8103.39, Messenger-Tab, 6 Targets. Aktionen: dreimal `snapshot`
(jeweils 51 Refs, 1174 AX-Knoten), zweimal `evaluate`, dazu die Pings des
Clients. Jede `request end`-Zeile im Lauf:

```
rebound=0/0
```

Also 0 Versuche, 0 Erfolge, ueber alle Requests der Sitzung. Tab-Zahl vor und
nach der Sitzung: 6, der Messenger-Tab blieb gebunden und unveraendert.

## Was die Zahl traegt und was nicht

Traegt:

- In einem ruhigen Desktop-Playbook laeuft keine einzige Rebind-Stelle an.
- Der Zaehler ist an der echten Sitzung sichtbar, ohne dass sich das Logformat
  sonst aendert.
- Headless kann grundsaetzlich nie zaehlen: alle 18 Aufrufstellen von
  `reboundDesktopPage` stehen hinter `cfg.Desktop`. Fuer Headless ist die
  Logik toter Code, nicht nur unbenutzte Reserve.

Traegt nicht:

- Eine Null in einem ruhigen Lauf beweist nicht, dass ein Pfad nie eintritt.
  Die Rebind-Aerme laufen nur bei transienten Fehlern ("Inspected target
  navigated or closed", "Execution context was destroyed", "Cannot find
  context with specified id") - also bei Kontextverlust waehrend einer Aktion.
  Genau der Fall trat in diesem Lauf nicht auf.
- Fuer eine Aussage "diese Stelle kann weg" braucht es einen Lauf, in dem der
  Kontext tatsaechlich stirbt (Tab-Wechsel auf der Windows-Seite, Navigation
  waehrend einer Aktion, schliessender Tab). Der ist nicht passiv zu
  bekommen, sondern nur mit einem bewusst gestoerten Lauf.

## Stand der Aufrufstellen (fuer 3.2)

`grep -c "reboundDesktopPage(" internal/agent/daemon/daemon.go` ergibt 19
Zeilen: die Definition und 18 Aufrufe. Verteilung nach umgebender Funktion
(gezaehlt, nicht geschaetzt):

```
2  handleSnapshot      2  handleMouseClick   1  handleContent
3  handleOpen          1  handleMouseMove    1  handleEvaluate
1  handleClick         1  handleFill         1  handleFindBest
2  handlePress         1  handleType         1  handleAct
1  resolveTargetDesktop
```

Konsequenz fuer roderik-5ad: Die Messung allein traegt keinen Rueckbau. Sie
traegt die Grenze - in Headless ist alles toter Code, und im ruhigen Desktop
kein Treffer. Wer 5ad bauen will, braucht den gestoerten Lauf als zweite
Messung, nicht die Annahme.

# Rebound unter gestoertem Kontext (Versuch, Stufe 3.1b)

Datum: 2026-11-16. Ticket: roderik-njp. Vorgaenger: roderik-4jy (ruhige
Messung, 0/0) und roderik-5ad (ohne Code geschlossen, weil die ruhige Messung
keinen Rueckbau traegt).

## Aufbau

Eigener Testbrowser statt Martins Fenster: Linux-Chromium mit
`--headless=new --remote-debugging-port=9334 --user-data-dir=/tmp/njp-profile`.
Daran eine Daemon-Session im Desktop-Modus (`--desktop`), damit `cfg.Desktop`
gilt und die Rebind-Arme ueberhaupt aktiv sind:

```
RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT=9334
RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1
./roderik agent-daemon --session njpA --desktop --profile /tmp/njp-profile
```

Der Anhang funktioniert: der Daemon findet den Port, haengt sich an, `open`
und `snapshot` laufen, `rebound=0/0` in jeder Zeile.

## Drei Versuche, den Kontext zu stoeren

1. Gebundenen Tab von aussen schliessen (`/json/close/<id>`), danach `open`.
   Ergebnis: `open: navigate: ... failed after 0s: context canceled`,
   `rebound=0/0`. "context canceled" steht nicht in `internal/drivererr`, gilt
   also nicht als transient. Danach ist die ganze Browser-Verbindung tot, auch
   `snapshot` antwortet nur noch "context canceled".

2. Zweite Daemon-Session auf demselben Browser (`njpB`) navigiert den
   gemeinsamen Tab weg, danach `click @e1` in `njpA` mit dem alten Ref.
   Ergebnis: `unknown ref "@e1" (run snapshot to refresh refs)`,
   `rebound=0/0`. Die Anfrage erreicht den Treiber gar nicht: der Daemon
   prueft die Ref-Gueltigkeit vorher und lehnt ab.

3. Klick auf einen Link, der die Seite selbst wegnavigiert (`@e1` auf
   example.com). Ergebnis: `click ok=true`, `rebound=0/0`. Der Klick ist
   erfolgreich, bevor der Kontext stirbt.

## Was das heisst

Ueber drei realistische Stoerungen hinweg ist keine einzige Rebind-Stelle
angesprungen. Zwei Gruende sind belegt:

- Die Anwendung faengt die typischen Faelle vorher ab (Ref-Gueltigkeit,
  Fehlerklassifikation). "context canceled" ist kein transienter Treiberfehler
  im Sinne von `drivererr`.
- Ein Kontext, der zwischen zwei Anfragen stirbt, wird beim naechsten Zugriff
  ohnehin neu geholt; der Arm braucht den Verlust *innerhalb* einer Anfrage.

Damit ist weiterhin keine der 18 Aufrufstellen als notwendig oder als
ueberfluessig belegt. Die Vermutung, die Arme seien kaum erreichbar, ist jetzt
gemessen gestuetzt, aber nicht bewiesen.

## Grenzen

- Gemessen gegen Chromium 144 (Linux, headless) im Desktop-Modus, nicht gegen
  Martins Desktop-Chrome 157 auf Windows. Dort koennen Tab-Wechsel und
  Fenster-Aktivierung anders wirken.
- Kein Versuch, den Fehler mit einem rohen CDP-Client mitten in einer Anfrage
  zu erzwingen (z. B. `Page.navigate` per eigenem WebSocket zwischen
  Ref-Aufloesung und Element-Zugriff). Das waere der naechste Schritt.

## Nebenbefund

Mit `--desktop` und einem absoluten Linux-Pfad als `--profile` protokolliert
der Daemon `using Windows user-data-dir = C:\Users\<name>\AppData\Local\Google\Chrome\User Data/tmp/njp-profile`,
also Windows-Basis plus Linux-Pfad. Der Anhang funktioniert trotzdem, weil er
danach den Debug-Port direkt probiert. Fuer den Testaufbau stoert es nicht; wer
den Desktop-Modus je mit Linux-Pfaden fahren will, sollte es nachziehen.

## Zweiter Versuch: erzwungene Navigation mitten in der Anfrage

Nach dem ersten Versuch (oben) blieb offen, ob die Arme ueberhaupt erreichbar
sind. Der zweite Versuch schiebt die Stoerung mit roher CDP weiter: der Test
`TestForcedReboundDuringEvaluate` (internal/agent/daemon, Gate
RODERIK_RUN_BROWSER_TESTS=1) startet einen httptest-Server, startet Chromium,
bindet Browser und Page direkt in eine Session mit `Config{Desktop: true}`,
laesst `handleEvaluate` einen Script mit rund 2,5 s Renderer-Zeit laufen und
schickt 400 ms spaeter eine eigene `Page.navigate`-Anfrage auf denselben
Target. Diese Anfrage geht am Daemon vorbei, seine Guards sehen sie nicht.

Ergebnis, sechs Laeufe (zweimal -count=3):

```
run 1: rebound attempts=1 successes=1 ok=true
--- PASS: TestForcedReboundDuringEvaluate (6.7s .. 7.8s)
```

Das heisst:

- Der Rebind-Arm in `handleEvaluate` ist erreichbar, feuert genau einmal und
  bindet die Seite neu.
- Die Anfrage erholt sich: der Retry laeuft auf der frischen Seite und liefert
  `result: "done"`. Ohne den Rebind waere der Aufruf mit einem transienten
  Fehler beim Aufrufer gelandet.
- Damit ist mindestens eine der 18 Aufrufstellen nachweislich tragend. Ein
  pauschaler Rueckbau der rebound-Logik ist ausgeschlossen.

Der Test ist ein Rennen gegen den Renderer: landet die Navigation zu frueh
(vor dem Script) oder zu spaet (nach seinem Ende), feuert nichts. Deshalb
versucht er es bis zu fuenfmal, protokolliert jeden Lauf und ueberspringt sich,
wenn die Stoerung nicht landet, statt rot zu werden. Mit 400 ms Vorlauf landete
sie in sechs von sechs Laeufen.

### Befund am open-Pfad

Dieselbe Stoerung gegen `handleOpen` (Navigation auf eine langsame Seite,
dann eine zweite Navigation hinein) liefert:

```
open: navigate: navigate to http://127.0.0.1:PORT/slow failed after 265ms:
navigation failed: net::ERR_ABORTED
```

`ERR_ABORTED` steht nicht in `internal/drivererr`, gilt also nicht als
transient: kein Rebind, der Fehler geht an den Aufrufer. Das ist der
alltagsnaechste Fall (jemand klickt, waehrend der Agent navigiert) und
verdient eine eigene Entscheidung, nicht stillschweigend eine Aenderung.

### Grenze dieses zweiten Versuchs

Gemessen gegen Chromium 144, headless, im Desktop-Modus einer In-Process-Session.
Die uebrigen 16 Aufrufstellen (click, fill, press, snapshot, content, ...) sind
weiterhin nicht gemessen: fuer jede braucht es eine eigene Stoerung, die den
Kontext genau waehrend dieser Aktion toetet.

## Dritter Versuch: open und snapshot (Entscheidung zu roderik-njp)

Nach der Entscheidung, nur die drei Aktionen mit dem meisten Verkehr zu messen,
sind zwei weitere Faelle im selben Harness gelaufen.

### open: feuert, seit der psp-Klassifikation

`TestForcedReboundDuringOpen`: Navigation auf eine langsame Seite, 400 ms
spaeter eine rohe Navigation auf denselben Target. Vor der Aenderung aus
roderik-psp kam `net::ERR_ABORTED` ohne Rebind, in fuenf von fuenf Laeufen.
Seit `browserdriver.ErrNavigationInterrupted` an der Navigate-Stelle angenommen
wird: `rebound=1/1`, Anfrage erholt sich, dreimal hintereinander gruen.

### snapshot: feuert nicht, auch nicht unter Druck

`TestForcedReboundDuringSnapshot` (inzwischen entfernt, weil er 25 s kostet und
nie feuert): Seite mit 1500 und danach 4000 Knoten, Navigation 120 ms
beziehungsweise 30 ms nach dem Start des Snapshots, fuenf Laeufe je Aufbau.
Ergebnis in allen zehn Laeufen: `rebound=0/0`, und der Snapshot war trotzdem
erfolgreich (`ok=true`).

Das ist ein Befund, kein Messfehler: eine Navigation toetet den
Accessibility-Abzug offenbar nicht, er liest weiter den alten Dokumentbaum und
kommt durch. Die snapshot-Arme greifen fuer diesen Stoerungstyp also nicht.

### click und fill: kommen nicht bis zum Treiber

Schon im ersten Versuch belegt (Abschnitt oben, Versuch 2): nach einer fremden
Navigation lehnt der Daemon mit `unknown ref "@e1" (run snapshot to refresh
refs)` ab, bevor ein Treiberaufruf entsteht. Fuer diese beiden Aktionen ist die
Ref-Gueltigkeit die Absicherung, nicht der Rebind.

### Ergebnis für roderik-njp

Gemessen: open (feuert, tragend), evaluate (feuert, tragend), snapshot (feuert
nicht), click und fill (kommen nicht bis zum Rebind). Ungemessen bleiben 13
Aufrufstellen, meist Leseoperationen mit demselben Muster wie snapshot. Der
Harness dafuer liegt in `internal/agent/daemon/rebound_forced_test.go`; wer eine
weitere Stelle messen will, kopiert `TestForcedReboundDuringOpen`.

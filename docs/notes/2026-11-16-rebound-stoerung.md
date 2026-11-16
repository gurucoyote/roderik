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

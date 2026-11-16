# Desktop-Anhang an Windows-Chrome gegen wand geprüft

Stand: 2026-11-16, Ticket roderik-p8o. Zweck: belegen, dass der Treibertausch
den Desktop-Pfad nicht kaputtmacht - ohne den laufenden Daemon und ohne die Tabs
des Nutzers anzufassen.

## Aufbau

- Chrome lief bereits aus einer früheren Sitzung, Port 9333, Chrome 157.0.8103.39,
  ein Seiten-Target: der Messenger-Tab des Nutzers.
- Der alte Daemon (Session mcp-desktop, noch das rod-Binary) lief weiter und
  wurde nicht beendet.
- Zweite Session mit dem wand-Binary:

```
RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT=9333 RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1 \
  ./roderik_wand agent-daemon --session wandprobe --desktop \
  --profile "C:\temp\chrome-debug-profile"
```

## Ergebnisse

- Anhang statt Neustart: vor und nach dem Start 6 Targets, davon 1 Seite. Kein
  Scaffold-Tab, keine Dublette, kein zweites Chrome.
- pages meldet einen Tab, attached true, Titel "(20+) Messenger | Facebook".
- snapshot -i liefert den AX-Baum der schweren SPA mit über 1450000er
  backendNodeIds. Die Snapshot-Kette läuft also auch im Desktop-Modus.
- Kein emuliertes Gerät: navigator.userAgent ist der echte Windows-UA
  (Chrome/157.0.0.0), platform Win32, dpr 1.5. NoDefaultDevice im Adapter wirkt
  unter wand genauso wie unter rod.
- navigator.webdriver ist false (fester Debug-Port, wie in der Skill-Regel).
- document.visibilityState ist "visible" bei hasFocus true. Die
  Anti-Occlusion-Flags des laufenden Chrome greifen.
- Trusted Input wirkt: press Tab verschiebt den Fokus von BODY auf den Link
  "Facebook", also über CDP Input und nicht per Seitenskript.

## Grenzen dieser Prüfung

- Getestet gegen Chrome 157, während wand das Protokoll auf Chrome 155 pinnt.
  Die benutzten Domänen (Target, Page, Runtime, Accessibility, Input, DOM)
  verhalten sich für diese Fälle unverändert; ein Versionssprung über den Pin
  hinaus ist aber ein Risiko für Randdomänen und gehört in die Pin-Politik
  (roderik-zto).
- Nicht geprüft: Maus-Klick und fill im Desktop-Modus. Beides deckt die
  Smoke-Suite headless ab, für Desktop fehlt ein eigener Fall.
- press Shift meldet "unsupported key". Das ist kein Treiberbefund: resolveKey
  kennt nur einzelne Tasten, Modifier laufen über den Kombinationsparser. Der
  Fall ist im Test press_test.go als erwarteter Fehler abgedeckt.

## Aufräumen

Session wandprobe beendet, Chrome blieb stehen, Messenger-Tab unverändert.
Der alte Daemon läuft weiter.

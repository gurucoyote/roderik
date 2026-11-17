# 2026-10-05 - Desktop-Attach startet Chrome neu und öffnet sichtbar example.com

Status: BEHOBEN (12.10.2026). Der Fix ist eingebaut und gebaut, siehe "Umgesetzt" unten.
Der feste Port ist aus dem Skill-Start-Hinweis entfernt; die Vorprüfung im Code ist da.
Rückfall am 11./12.10.2026: dieselbe Falle war wieder aktiv (fester Port 9333 im
Skill-Start-Hinweis), plus ein unbefristeter Minuten-Poller. Ergebnis 470 sichtbare
example.com-Fenster zwischen 03:42 und 10:04 an einem Morgen.

## Historisch (05.10.2026)

Stand 05.10.2026, 11:00: Workaround B ist umgesetzt. Daemon `mcp-desktop` läuft ohne
`RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT` (dynamischer Port, im Lauf 49340), das Debug-Profil
wurde vorher beendet. Beleg: im neuen Daemon-Log genau EINE "spawning chrome"-Zeile (der
Erststart), danach über einen vollen Ernte-Lauf keine weitere, kein example.com-Fenster
mehr. Preis des Workarounds: in dieser Sitzung meldet die Seite `navigator.webdriver=true`
(echter Windows-UA bleibt), also die Cloudflare-Schwäche der Regel vom 04.10.2026.

## Symptom

Bei jedem Abruf von Messenger-Nachrichten öffnet sich im Vordergrund ein sichtbares
Chrome-Fenster/-Tab mit der Scaffold-Seite https://example.com/roderik-sync. Störend, weil
es den Nutzer bei der Arbeit unterbricht.

## Beleg

Daemon-Log /tmp/roderik-desktop.log, Desktop-Session mcp-desktop, fester Port 9333
(RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT=9333): während eines Ernte-Laufs viele Einträge
"spawning chrome ... chrome.exe [--remote-debugging-port=9333 ... --user-data-dir=C:\temp\chrome-debug-profile ...] https://example.com/roderik-sync"
- z.B. zwischen 10:07:30 und 10:27:40 allein 15 Startversuche in einem Lauf.

## Ursache

`internal/desktop/desktop.go`, `AttachToWindowsChrome`:

- Zeile 62: erster Pfad prüft `devToolsFromActivePortForProfile` - die Datei
  `DevToolsActivePort` im Profilordner.
- Mit einem FIXEN Debug-Port schreibt Chrome diese Datei NICHT. Die Prüfung schlägt also
  immer fehl, obwohl Chrome läuft.
- Zeile 77 folgt: "no existing Chrome DevTools endpoint detected; launching Chrome" ->
  Zeile 92 `startWindowsChrome`. Chrome ist auf dem Profil aber schon offen; der neue
  Aufruf wird an die laufende Instanz weitergegeben und öffnet dort sichtbar die
  übergebene Startseite (example.com/roderik-sync).
- Der Direkt-Poll auf den konfigurierten Port existiert (Zeile 99 bis 103), aber erst
  NACH dem Startversuch.

`AttachToWindowsChrome` wird vom Daemon pro Bedarf aufgerufen
(`internal/agent/daemon/daemon.go:59`: `daemonAttachDesktop = desktop.AttachToWindowsChrome`,
u.a. über `reboundDesktopPage`), deshalb passiert es mehrfach pro Lauf.

## Umgesetzt (12.10.2026)

Der oben geplante Fix ist eingebaut: `internal/desktop/desktop.go`, in
`AttachToWindowsChrome` steht direkt vor der Zeile "no existing Chrome DevTools endpoint
detected; launching Chrome" jetzt die Vorprüfung des konfigurierten Ports (ein Versuch je
Host, 100 ms Pause). Läuft dort schon Chrome, wird nur angehängt ("found configured debug
port %s; attaching without launching"). Gebaut mit `go build -o roderik_linux .`,
`go test ./internal/desktop/...` grün, `go vet` sauber.

Zweite Stelle: `messenger-chat-export/scripts/config.json`, Feld `start_hint`, ohne
`RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT` (dynamischer Port als Standard).

Drittes: der Minuten-Poller ist jetzt `messenger-chat-export/scripts/poller.sh` (lag
vorher im Session-Scratch und wurde weggeprunt, lief aber weiter) und stoppt von selbst
nach 5 Fehlrunden in Folge oder nach 12 h Laufzeit. Aus per `rm /root/audio/pe_poll.on`.

## Geplant war (05.10.2026)

Vor dem Startversuch (vor Zeile 67/77) prüfen, ob auf `desktopRemoteDebugPort()` bereits
ein DevTools-Endpunkt antwortet, und dann nur anhängen:

```go
if port := desktopRemoteDebugPort(); port != "0" {
    if wsURL, hostUsed, err := pollWebSocketURLForPort(ctx, logf, port,
        pollConfig{MaxAttempts: 1, Pause: 100 * time.Millisecond}); err == nil {
        logf("found configured debug port %s; attaching without launching\n", port)
        return attachViaWebSocket(logf, wsURL, hostUsed)
    }
}
```

Damit bleibt das Starten für den Fall "Chrome läuft wirklich nicht" erhalten, und der
feste Port (Regel vom 04.10.2026, webdriver=false) kostet kein sichtbares Fenster mehr.

Nötig dazu: `go build`, Daemon-Neustart, ein Ernte-Lauf end-to-end (voller Makro-Lauf mit
festem Port ist laut roderik-interactive-browser noch nicht nachgemessen).

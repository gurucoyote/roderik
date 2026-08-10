# Roderik Desktop: Hintergrund-/Occlusion-Fix fuer zuverlaessigen trusted Input

Datum: 2026-08-10
Status: VERIFIZIERT live am Interrail-Flow

## Problem

Beim interaktiven Desktop-Mode (Roderik steuert einen echten Windows-Chrome per CDP,
der Nutzer kann parallel selbst arbeiten) funktionieren trusted Input-Events
(`press`, `mouse_click`, `type`) NUR, solange das Chrome-Fenster im Vordergrund
und fokussiert ist.

Sobald das Fenster von anderen Windows-Fenstern ueberdeckt wird (der Nutzer arbeitet
in einer anderen App), stoppt die Input-Verarbeitung:
- `mouse_click` lief in 4.6s in den Timeout, keine Klicks kamen an
- `press`/`click` registrierten nicht, das Feld blieb leer
- `evaluate` und `fill-form-cdp` funktionierten weiter (nur die trusted Input-Pfade degradierten)

Das blockierte Martins Workflow erheblich, weil er effektiv nicht parallel arbeiten
konnte, waehrend eine Roderik-Session lief.

## Wurzelursache (Kette)

Fenster-Zustand -> document.visibilityState -> Renderer-Drosselung -> trusted Input tot

1. Windows meldet den Tab als hidden, sobald das Fenster ueberlagert (occluded) wird -
   nicht nur bei Minimierung.
2. `document.visibilityState` flippt auf "hidden".
3. Chromium behandelt den Tab als Hintergrund und drosselt Rendering + Event-Verarbeitung.
4. CDP Input-Domain-Events (`isTrusted=true`) kommen nicht mehr sauber an.

WICHTIG: `document.hasFocus()` ist KEIN brauchbarer Indikator - es bleibt "true",
auch wenn die Klicks tot sind. Der zuverlaessige Indikator ist `document.visibilityState`.
(Detail: Reines Minimieren per Windows setzt visibilityState NICHT konsistent auf
"hidden"; verdeckt-hinter-Fenstern ist dagegen konsistent "hidden".)

## Loesung

Chrome mit drei Anti-Occlusion/Backgrounding-Flags starten:

```
--disable-backgrounding-occluded-windows   <- der entscheidende
--disable-renderer-backgrounding
--disable-background-timer-throttling
```

Diese Flags verhindern, dass Chromium ein ueberdecktes Fenster als "hidden" behandelt
und die Input-Verarbeitung drosselt. Die Fenster-zu-visible-Kette bleibt damit im
Hintergrund intakt.

Eingebaut in `internal/desktop/desktop.go`, `buildWindowsChromeLaunchArgsForPort`
(gilt fuer alle Desktop-Launches). Damit ist die fruehere Workaround-Variable
`RODERIK_DESKTOP_MINIMIZED=1` (Fenster minimieren, um nicht zu stoeren) NICHT mehr
noetig/ueberholt - mit den Flags kann das Fenster sichtbar im Hintergrund liegen,
ohne die Input-Verarbeitung zu verlieren.

## Verifikation (live 2026-08-10)

A/B-Test an zwei isolierten identischen Test-Chrome-Instanzen auf Windows
(eigenes Profil, eigene Ports, gleiche Seite example.com):
- OHNE Flags: verdecktes Fenster -> visibilityState "hidden", CDP-Aufruf stockte/Timeouts.
- MIT Flags: verdecktes Fenster -> visibilityState "visible", Messung sauber.

Danach am ECHTEN Interrail-Tab (Daemon mit neu gebautem Binary, Fenster von einem
maximierten Notepad vollstaendig ueberdeckt):
- `document.visibilityState` = "visible" (hasFocus=false, aber irrelevant)
- trusted `press Tab` hat den Fokus tatsaechlich bewegt:
  activeElement ging von `BODY.my-account-page-*` auf `A.cmp-page__skiptomaincontent-link`
- kein Timeout, keine "context deadline exceeded"

=> Bewiesen: trusted CDP-Input landet jetzt auch bei verdecktem Fenster; der Nutzer
kann parallel in anderen Apps arbeiten, waehrend Roderik weiter interagiert.

## Nebenerkenntnisse (rod/go-rod, fuer kuenftige Debug-Sessions)

- rod's `Page.Call(ctx, sessionID, method, params)` ist der oeffentliche rohe-CDP-
  Escape-Hatch fuer Befehle, die go-rod's `lib/proto` nicht abdeckt. Als sessionID
  `string(page.SessionID)` uebergeben, damit es zum richtigen Target routet.
- NICHT jede CDP-Methode existiert in jeder Chrome-Version: `Emulation.setPageVisibilityOverride`
  und `Emulation.setEmulatedVisibility` waren in Chrome 151 "not found" (entfernt).
  Die Launch-Flag-Loesung ist daher der robuste Weg (reine Visibility-Emulation gibt
  es nicht mehr).
- rod's `Page.Eval` wrappt das JS-String als `(<js>).apply(this, arguments)` - das
  String MUSS also eine Funktions-Expression sein (z.B. `() => document.visibilityState`),
  kein plain Expression und kein Statement mit `return`.
- rod's `Browser.Close()` sendet `Browser.close` und beendet die GESAMTE Chrome-Instanz
  (auch den interaktiven Browser des Nutzers) - niemals auf einer Shared/Desktop-Session
  aufrufen. Stattdessen ueber die Page-level WebSocket verbinden (aus `/json`), das
  umgeht auch den Single-Connection-Konflikt mit einem laufenden Daemon.

## Aufraumarbeit (noch offen)

- Test-Chrome-Instanzen auf Windows (viso-test-profile, viso-test-profile2, Ports 9300/9301)
  koennen beendet/geloescht werden.
- Test-Skripte liegen unter /root/visovr-test/ (kann archiviert oder geloescht werden).

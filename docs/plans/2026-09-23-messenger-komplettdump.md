# Plan: Facebook-Messenger-Unterhaltung komplett dumpen + transkribieren

Datum: 2026-09-23
Status: ABGESCHLOSSEN am 2026-09-24 - Verfahren erprobt, Ergebnis liegt vor
Ergebnis-Doku: docs/messenger-conversation-export.md
Skill: messenger-chat-export

## Ergebnis (2026-09-24)

- Zeitfenster: 23.09.2026 (Nacht zum 24.09. eingeschlossen), Chat "Pe": 65 Nachrichten
  (25 Audio, 33 Text, 7 ohne Text).
- 25 von 25 Audios geholt und geprueft (OggS + ffprobe-Dauer gegen die Dauer in der
  Blase, 0 Abweichungen), 25 von 25 transkribiert, Enddokument:
  pe_2026-09-23_unterhaltung.txt.
- Alle drei alten Blocker sind geloest (Scroll-Container, Blob-URL-Mitschnitt,
  Zeitstempel aus den lokalen Registern). Details und Fallen in der Ergebnis-Doku.

## Ziel

Eine komplette Messenger-Unterhaltung (Text + Audio) herunterladen, Audio
transkribieren, alles in EINEM Dokument in Gesprächsreihenfolge mit Absender und
Zeitstempel vorliegen haben.

## Alte Blocker (aus docs/mcp-playbooks.md, docs/messenger-graphql-rnd.md)

1. Scrollen in die Vergangenheit scheiterte (Mausrad / JS-scrollBy) -> nur der
   sichtbare Ausschnitt war erreichbar.
2. Zuordnung Audio-Datei zu Chat-Blase war unzuverlaessig (DOM-Heuristik +
   Reihenfolge der Media-Requests).
3. Zeitstempel im DOM nur relativ ("Today at 3:24 PM").

## Was der aktuelle Projektstand neu mitbringt

- network_set_logging als Makro-Global, Response-Bodies per network_save
  (Datei auf Platte) abholbar -> GraphQL-Antworten sind auswertbar.
- console_enable/console_list, dialog_auto -> weniger stille Haenger.
- Macro-Engine mit evaluate, press, scroll_into_view, mouse_move/click, sleep,
  log -> mehrstufige Laeufe in einem Aufruf.
- Daemon-Action-Pattern (roderik-daemon-action) -> fehlende Aktionen (z.B.
  mouse-wheel) sind klein nachzuruesten.

## Geplantes Vorgehen

1. Desktop-Daemon (Windows Chrome, chrome-debug-profile), Facebook einloggen
   (Martin, interaktiv im Fenster).
2. Ziel-Thread oeffnen, network_set_logging(true).
3. Historie nachladen: Scroll-Container finden, dann wiederholt nach oben
   (scrollTop / trusted Wheel / PageUp) mit Warten, bis kein Nachladen mehr
   passiert. Fortschritt ueber Anzahl GraphQL-Antworten messen.
4. GraphQL-Antworten per network_save auf Platte schreiben, dann mit Python
   parsen: message_id, timestamp, sender, text, Attachments (inkl. Audio-URL).
5. Audio: erst pruefen, ob die URL aus dem GraphQL direkt abholbar ist
   (netzwerk-save / fetch). Fallback: jeden Clip im UI abspielen und die
   Media-Antwort speichern.
6. Transkription mit /root/audio/transcribe.sh (whisper medium, Standard).
7. Ein Dokument bauen: chronologisch, Absender, Zeitstempel, Text, Transkript.

## Messkriterien (kein "ungefaehr")

- Aeltester extrahierter Zeitstempel vs. tatsaechlicher Gespraechsbeginn.
- Anzahl extrahierter Nachrichten vs. Anzahl DOM-Blasen nach vollem Laden.
- Anzahl Audio-Dateien vs. Anzahl Audio-Blasen; jede Datei mit message_id.
- Jede Zeile im Endergebnis hat eine Quelle (GraphQL-ID), keine Heuristik.

## Offene Entscheidungen

- Thread: welcher? (Pe?)
- Audio-Weg: URL-Fetch (schnell, neue Requests) vs. Playback+Media-Capture
  (langsam, aber "nur beobachten" wie in messenger-graphql-rnd.md gefordert).
- Sprache/Format des Enddokuments (txt / md / docx).
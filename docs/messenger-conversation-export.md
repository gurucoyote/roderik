# Messenger-Unterhaltung komplett exportieren (Text + Audio)

Datum: 2026-09-24
Status: Verfahren erprobt - erster vollstaendiger Lauf fuer Chat "Pe", Tag 23.09.2026
Skill: `messenger-chat-export` (Hermes) - enthaelt dieselbe Prozedur plus fertige
Hilfsskripte.

Diese Datei ersetzt die alten Anleitungen in `docs/mcp-playbooks.md` (Abschnitte
"Messenger DOM Walk", "Messenger Voice Message Capture", "Bulk Download"). Die alten
Abschnitte beschreiben Wege, die nachweislich nicht funktionieren (siehe "Was frueher
scheiterte").

## Ergebnis (Stand 24.09.2026, 01:45)

- Zeitfenster: Mittwoch 23.09.2026 09:12 bis Donnerstag 24.09.2026 01:32 (Nacht
  eingeschlossen). Kurz nach Mitternacht war "heute" = 24.09. noch leer; der gemeinte
  Tag war der 23.09.
- 65 Nachrichten im Fenster: 25 Sprachnachrichten, 33 Textnachrichten,
  7 Nachrichten ohne Text (Emoji/Anhang).
- 25 von 25 Sprachnachrichten als Datei geholt.
- Pruefung jeder Datei: `OggS`-Kopf vorhanden, `ffprobe`-Dauer innerhalb 2 s der Dauer
  aus der Chatblase. Null Auffaelligkeiten.
- Zeitstempel aus den lokalen Registern (Millisekunden), nicht aus den relativen
  DOM-Labels.
- Gegenprobe Textbestand gegen den Suchindex (`ftsIndexV3`): jede dort gefuehrte
  Nachricht ist in der Liste; Emoji-Nachrichten stehen dort ohne Textknoten im DOM und
  sind als "kein Text erfasst" markiert.
- Enddokument: `pe_2026-09-23_unterhaltung.txt` (chronologisch, Absender, Zeit,
  Text bzw. Audio-Dauer + Transkript).

## Nachtrag 24.09.: die Nachrichten der Nacht

- Der Client synchronisiert nicht dauerhaft live. Nach ~1,5 h Leerlauf zeigte das
  lokale Register als neuesten Eintrag 23:18:58, obwohl inzwischen weiter geschrieben
  worden war. Ein `location.reload()` brachte den Rest (Register 371 -> 538 Eintraege)
  und damit die Nacht-Nachrichten 01:26 (Audio, Pe, 1:22) und 01:32 (Text, You).
- Die virtualisierte Liste wirft den NEUESTEN Bereich weg, wenn man weit nach oben
  blaettert; der Container-Boden ist dann nicht das Gespraechsende. Richtig ist: Seite
  neu laden, sofort ernten, nur wenige Schritte nach oben.
- Zwei Erntelaeufe duerfen NICHT per Ueberschreiben zusammengefuehrt werden: dieselbe
  Nachricht wird mal mit und mal ohne Play-Knopf gerendert. Im Lauf schrumpfte die
  Audio-Zahl von 25 auf 9, bis feldweise gemergt wurde (audio = ODER, Dauer/Text =
  nicht leerer Wert).

## Was frueher scheiterte und warum

1. **Scrollen in die Vergangenheit.** Falsches Element und keine Wartezeit. Mausrad und
   kleines `scrollBy` auf dem Fenster bewegen den Chat nicht. Richtig ist der
   Scroll-Container in `[role="main"]` (ComputedStyle `overflow-y auto|scroll`,
   `scrollHeight > clientHeight`), den man taggt und dann in Schritten
   `scrollTop -= 700..900` mit ~1,3 s Pause nachlaedt. Wachsender `scrollHeight`
   beweist das Nachladen (im Lauf: 8750 -> 15542 -> 41556).
2. **Zuordnung Audio zu Chatblase.** Drei Fehlannahmen: (a) ein Play-Klick per
   JavaScript startet die Wiedergabe nicht, (b) die Audiodaten liegen nicht im
   Netzwerkverkehr, (c) "der neueste Media-Eintrag" ist nicht "der zuletzt gespielte
   Clip". Ergebnis damals: 12-mal dieselbe 22-KB-Datei. Richtig ist der vertrauenswuerdige
   Maus-Klick plus Mitschnitt der `blob:`-URL aus dem Play-Hook des losgeloesten
   audio-Elements; die Bytes kommen per `fetch()` aus der Blob-URL.
   `network_save` scheitert bei `blob:` ("No resource with identifier found").
3. **Zeitstempel.** Das DOM liefert nur "Wednesday 2:25pm" - innerhalb einer Woche
   mehrdeutig, und Sprachnachrichten haben gar keinen Text, tauchen also im
   Textsuchindex nicht auf. Richtig ist der Join ueber die Message-ID gegen die lokalen
   Register (`messenger_web_fts_v1_*` / `ftsIndexV3` und `reverb_v1_*` / `message`).
4. **E2EE.** Thread-URLs der Form `/messages/e2ee/t/<id>/` sind Ende-zu-Ende
   verschluesselt: im Netzwerkverkehr gibt es keinen Klartext. Text kommt aus dem DOM,
   Audio aus der Blob-URL des Players. GraphQL als Textquelle ist damit erledigt
   (siehe `docs/messenger-graphql-rnd.md`, Abschnitt bleibt historisch).
5. **Chrome-Downloadsperre.** Chrome laesst pro Website genau EINEN automatischen
   Download durch, danach wird jeder weitere wortlos verworfen. Dafuer gibt es jetzt die
   Daemon-Aktion `allow-downloads` (siehe unten).

## Ablauf (so gelaufen, in dieser Reihenfolge)

1. Desktop-Daemon auf das Windows-Chrome:
   ```bash
   RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1 ./roderik_linux agent-daemon \
     --session mcp-desktop --desktop --profile "C:\temp\chrome-debug-profile"
   ```
   Chat-Thread im Fenster oeffnen; Login macht der Nutzer selbst.
2. Download-Erlaubnis (einmal pro Browser-Sitzung, nicht pro Download):
   ```bash
   ./roderik_linux agent-client --session mcp-desktop --json \
     allow-downloads "C:\Users\Spernau\Downloads"
   ```
3. Historie laden: Scroll-Container finden und taggen (`__msgscroll`), dann in Schritten
   nach oben, jeweils ernten. Die Liste ist virtualisiert - nur was im DOM ist, ist
   erntbar.
4. Ernten: pro `[data-message-id]` Absender/Dauer aus `aria-label` +
   `innerText`, Text aus `div[dir="auto"]` ohne `aria-hidden`-Vorfahren
   (Live-Region-Texte "Enter, Message sent" / "Seen by" wegfiltern). Kumulieren in der
   Seite, Schluessel = Message-ID.
5. Zeitstempel zuordnen: Message-ID gegen die lokalen Register (IndexedDB) joinen.
6. Audio pro Clip: Play-Hook installieren (mitschneiden + stummschalten),
   `scrollIntoView({block:'center'})`, Koordinaten des Play-Knopfes lesen,
   `mouse_click(x, y)`, neue `blob:`-URL aus dem Play-Log nehmen, per `fetch()` holen und
   als `<tag>_<hhmm>_<sender>_<dauer>_<messageId>.ogg` ablegen. Pro Makro-Aufruf etwa
   12 Clips (Makro-Timeout 240 s), Fortschritt in der Seite halten.
7. Verifikation: OggS + ffprobe-Dauer gegen die Dauer aus der Blase.
8. Transkription: `bash /root/audio/transcribe.sh /root/audio/<ordner>/*.ogg`
   (whisper medium).
9. Dokument inkrementell bauen: waehrend Schritt 8 alle 30 s neu bauen, atomar
   schreiben (tmp + `os.replace`), fehlende Transkripte und textlose Nachrichten
   ausdruecklich markieren. Enddatei zusaetzlich nach
   `C:\Users\Spernau\Downloads\` kopieren.

## Auf Anruf aktualisieren (der Ein-Befehl-Weg)

Fuer "hol den neuesten Verlauf" nur diesen Aufruf fahren. Er macht in einem Zug:
Downloads erlauben, Seite neu laden, neuestes Fenster ernten, feldweise in den Zustand
mischen, fehlende Sprachnachrichten per vertrauenswuerdigem Klick holen und pruefen,
neue Clips im Hintergrund transkribieren, Dokument bauen und den Stand ausgeben.

```bash
python3 ~/.hermes/skills/devops/messenger-chat-export/scripts/update_export.py \
  --tag pe_2026-09-23 --start 2026-09-23 \
  --title "Unterhaltung Messenger, Chat Pe" \
  --audio-dir /root/audio/messenger_pe_2026-09-23 --session mcp-desktop
```

- `--start` ist der lokale Tag, ab dem das Dokument gilt (00:00); alles bis jetzt kommt
  dazu, auch die Nacht danach und der naechste Morgen.
- Der Zustand liegt in `<audio-dir>/state.json` (Gedaechtnis des Laufs: geerntete
  Nachrichten + Liste). Diese Datei nicht loeschen, sonst muessen alle Clips neu geholt
  werden.
- Der Lauf ist idempotent: Vorhandenes bleibt, nur Fehlendes wird geholt; mehrfaches
  Aufrufen ist harmlos.
- Neue Transkripte laufen im Hintergrund, das Dokument waechst mit. Ein zweiter Aufruf
  baut danach den Endstand.
- Der Windows-Download-Ordner ist nur Transportweg: am Ende jedes Laufs werden dort alle
  Clip-Dateien geloescht, deren Message-ID schon im Audio-Ordner liegt. Fremde Dateien
  und die Dokument-Kopie bleiben liegen. Abschalten mit `--no-cleanup`.
- Stand 24.09.2026: 26 Clips geholt und geprueft, 26 Transkripte, Dokument 21952 Bytes
  (70 Nachrichten), Windows-Downloads danach ohne Clip-Reste.

Belege vom ersten Einsatz (24.09.2026): Lauf 1 holte die Nachrichten bis 08:01 Uhr
(70 Nachrichten statt 65) und den neuen Clip 07:56 (1:14, Pruefung 73,8 s), Lauf 2 fand
nichts mehr zu holen (offen: 0) - Idempotenz nachgewiesen.

## Anrufe und Emoji (Nachtrag 24.09.)

Zeilen "ohne Text" sind keine Anrufe, sondern meist grosse Emoji (im DOM ein Bild mit dem
Emoji als Alternativtext). Die Ernte liest diesen Alternativtext aus, das Dokument zeigt
"Emoji: <Zeichen>".

Anrufe erscheinen als Nachrichtenzeile ohne Textinhalt im Text-Element; der sichtbare
Wortlaut steht im Zeilentext. Die Ernte prueft Text und aria-label auf
anruf|call|verpasst|missed und uebernimmt die Dauer, wenn der Client sie nennt. Ergebnis
im Dokument: eine Zeile je Anruf plus Kopfzeile "Anrufe: N" mit Datum, Uhrzeit, Dauer und
Wortlaut. Beleg am 23.09.: 21:46 Pe "Audio call 39 secs" (39 Sekunden), 21:47 und 21:50
verpasste Anrufe. Vorher waren diese drei unter "ohne Text" verborgen.

Strukturhinweis: Nachrichten sind im DOM `[data-message-id]` mit
`aria-roledescription="message"`, nicht `role="row"` - die role=row-Treffer gehoeren zur
Chat-Liste links.

## Einzelnen Tag in der Vergangenheit exportieren

```bash
python3 ~/.hermes/skills/devops/messenger-chat-export/scripts/export_day.py \
  --date 2026-09-22 --chat-label "Chat Pe" --session mcp-desktop
```

- Eigener Ordner `/root/audio/<prefix>_<datum>/` mit eigenen Clips, Transkripten,
  `state.json` und Dokument `<prefix>_<datum>_unterhaltung.txt`.
- Vollstaendigkeitspruefung: der Suchindex kennt jede Textnachricht des Tages, der Lauf
  stoppt erst, wenn alle geerntet sind ("Textabdeckung laut Suchindex: X von X"). Fuer die
  Audio-Seite gibt es keine unabhaengige Quelle - das ist die Grenze der Methode.
- Transkription laeuft sequenziell (ein Aufruf fuer alle Clips). Nie einen Prozess pro
  Clip starten: 10 parallele whisper-medium-Modelle legen den Rechner lahm.
- `--max-steps` (Standard 60) begrenzt das Zurueckblaettern; bleibt die Abdeckung unter
  100 Prozent, hochsetzen.
- Idempotent: erneuter Lauf holt nur Fehlendes.

Ergebnis 22.09.2026: 17 Nachrichten, 9 Audio, 7 Text, 1 ohne Text; alle 9 Clips geprueft
(Dauer gegen die Blase, keine Abweichung), 9 Transkripte, keine Luecke. Dokument:
`/root/audio/pe_2026-09-22/pe_2026-09-22_unterhaltung.txt` (40 Zeilen, 5002 Bytes).

## Dateien und Pfade des Laufs

- Clips + Transkripte + Ergebnis: `/root/audio/messenger_pe_2026-09-23/`
- Zustand des Laufs (Gedaechtnis, nicht loeschen): `/root/audio/messenger_pe_2026-09-23/state.json`
- Ein-Befehl-Update + Bausteine: `~/.hermes/skills/devops/messenger-chat-export/scripts/`
  (`update_export.py`, `macros/harvest.js`, `macros/fetch_clip.js`, `assemble.py`,
  `watch_assemble.sh`, `export_keep.py`, `runmacro.sh`, `macroout.py`)
- Geerntete Nachrichtenliste: `/tmp/pe_keep.json`
- Bau-Skript: das Skill-Skript `messenger-chat-export/scripts/assemble.py`
  (in diesem Lauf `/tmp/assemble.py`), Watcher: `scripts/watch_assemble.sh`
- Kopie fuer den Nutzer:
  `C:\Users\Spernau\Downloads\pe_2026-09-23_unterhaltung.txt`

## Fallen (Makro-Engine und Daemon)

- Goja-Makros kennen kein `window`/`document`; Seitenzustand nur ueber
  `evaluate(...).result`.
- Kein Top-Level-`return`; Wert des letzten Ausdrucks ist das Ergebnis.
- `evaluate()` wartet keine Promises ab: Arbeit anstossen, Ergebnis in `window.__x`,
  nach `sleep()` zweites `evaluate`.
- Der Seitenzustand ueberlebt einen Daemon-Neustart. Vor einem Wiederholungslauf
  `window.__dlDone`/`window.__knownBlobs` zuruecksetzen, sonst meldet der Batch "done"
  und tut nichts (genau das passierte beim ersten Versuch nach dem Neustart).
- `allow_downloads` muss ueber die Browser-Verbindung gehen (`page.Browser()`); ueber die
  Seiten-Session laeuft `Browser.setDownloadBehavior` in einen Timeout. Der Aufruf kann
  direkt nach einem Seitenwechsel in einen Timeout laufen - dann per CLI wiederholen und
  die Makro-Zeile weglassen.
- Eine Blase im Zustand "Pause" (Clip laeuft noch) pausiert beim naechsten Klick statt
  abzuspielen: Zustand pruefen, einmal stoppen, dann klicken.
- Clips ausserhalb des geladenen Fensters muessen erst per Scrollen ins DOM geholt
  werden; das Scrollziel ist nicht stabil, zur Sicherheit von unten nach oben arbeiten.

## Offene Punkte

- Das Feature `allow-downloads` (Daemon-Aktion, Makro-Global, Client-Parsing, Tests) ist
  noch nicht committet - siehe `git status`.
- Ein Satz in AGENTS.md (Abschnitt "Messenger DOM Walk") behauptet noch, Scrollen in
  aeltere Nachrichten funktioniere nicht. Die Korrektur braucht eine Bestaetigung von
  Martin, das Schreibfenster lief ab.
- Objektive Gegenprobe auf Chats mit anderen Teilnehmern (Gruppenchat, Medienanhang)
  steht aus.
- Der Zeitraum endet mit dem, was der Client kennt. Fuer einen laufenden Chat heisst das:
  unmittelbar vor dem Export neu laden, sonst fehlt der letzte Rest.

## Offen: Anhaenge und vier Zeilen am 21.09.

- Anhaenge (Text-/Office-Dateien) sind im DOM sichtbar: am 21.09. liest eine Inspektion
  den Namen "Bird_Geschichte_stichpunkt_final.txt" aus dem HTML einer Zeile. Die Ernte
  uebernimmt den Namen noch NICHT; das Dokument zeigt weiter "(kein Text erfasst)".
- Betroffen sind am 21.09. vier Zeilen: 12:38, 14:48, 15:04 und 22:00. Die Zeile 22:00 ist
  laut Inspektion ein verpasster Anruf ("Missed audio call ..."), wird aber noch nicht als
  Anruf gezaehlt.
- Beobachtung: eine Einzelinspektion mit langsamem Scrollen sieht den Text dieser Zeilen,
  der Tageslauf bisher nicht. Vermutung: der Inhalt wird verzoegert nachgeladen und die
  Zeile ist beim Ueberfahren noch leer.
- Naechster Schritt: diese IDs gezielt anfahren und nach dem Sichtbarwerden laenger warten
  (zwei bis drei Sekunden), dann erneut lesen; danach Anhang-Download als eigene Ausbaustufe
  (Martin: nicht jetzt wichtig, aber fuer spaeter gewuenscht).

## Notiz: Offline-Datenexport (nicht gebraucht, nur festgehalten)

Fuer die alte Historie (der Chat ist mehrere Jahre alt) ist der Browserweg ungeeignet.
Die Notiz mit beiden Exportwegen (allgemeiner Facebook-Datenexport und der eigene Download
fuer Ende-zu-Ende-verschluesselte Chats), der JSON-Struktur, den Fallstricken und dem, was
daraus gebaut werden kann, liegt im Skill:
~/.hermes/skills/devops/messenger-chat-export/references/offline-datenexport.md

Entscheidung vom 24.09.2026: kein Cronjob, Export nur von Hand anstossen; der tagweise
Ruecklauf ist gestoppt (gefahren bis 07.09.2026); leere Tagesordner bleiben als Marker.

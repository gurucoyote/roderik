# Abnahme Stufe 2 am echten Playbook (Messenger)

Stand: 2026-11-16, Ticket roderik-w00. Durchgeführt mit dem wand-Binary
(roderik_wand) als eigene Session am laufenden Windows-Chrome 157, Port 9333.
Der alte Daemon (Session mcp-desktop, rod-Binary) blieb unangetastet.

## Ablauf

1. Session wandprobe angehängt, keine neue Chrome-Instanz, kein neuer Tab.
2. Zustand gelesen: URL /messages/, Titel "(20+) Messenger | Facebook",
   visibilityState visible.
3. Zählwerte im Chat: 14 Zeilen mit role=row, 4 Thread-Links.
4. snapshot -i: 51 Refs mit Rolle und Name, unter anderem die Tabs All, Unread,
   Groups und das Suchfeld "Search Messenger".
5. Klick auf den Ref "Chats", also dasselbe Ziel, in dem die Seite schon stand.
   Ergebnis: Refs invalidiert, URL /messages/t.
6. Frischer Snapshot, dann Klick auf das Suchfeld: activeElement ist die
   Combobox "Search Messenger".
7. Trusted getippt mit `type @e17 "wandprobe"`: Feld enthält "wandprobe",
   Länge 9, Eingabe kam über CDP-Input an.
8. Aufgeräumt: Feld per nativer Setter plus input-Event geleert, Escape
   gedrückt. Danach Länge 0, weiterhin 14 Zeilen und 4 Threads, URL /messages/t.
9. Session beendet, Chrome lief weiter, ein Seiten-Target.

## Ergebnis

Der komplette Desktop-Pfad trägt mit wand: Anhang, AX-Baum auf einer schweren
SPA, Ref-Auflösung, trusted Klick, trusted Tastatureingabe, Refs-Invalidierung
und frische Snapshots. Das ist mehr als der Anhang aus roderik-p8o, weil hier
Schreiben in ein echtes Formularfeld dabei war.

## Was sich am Messenger-Zustand geändert hat

- Die URL steht jetzt auf /messages/t statt /messages/. Das ist dieselbe
  Chats-Ansicht, ausgelöst durch den Klick auf "Chats".
- Kein Chat wurde geöffnet, also keine Nachricht als gelesen markiert.
- Das Suchfeld ist leer, die Thread-Liste unverändert (14 Zeilen, 4 Threads).

## Grenzen

- Kein Öffnen einer Unterhaltung und kein Absenden, absichtlich: das würde
  Lesestatus verändern.
- Kein Sprachnachricht-Download, kein Upload. Diese Pfade deckt der Skill
  messenger-chat-export ab und sind hier nicht Teil der Abnahme.
- Kein zweiter Lauf gegen Chrome mit Standard-Port 0. Der feste Port 9333 war
  die ganze Zeit aktiv, also war navigator.webdriver durchgehend false.

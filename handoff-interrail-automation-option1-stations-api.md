# Handoff: Option 1 — Interrail-Stations-Such-API finden und Station direkt per ID committen

Datum: 09.08.2026 (Abend)
Status: NEUER WEG. Ziel dieses Handoffs: die Stations-Such-API finden, die das
Interrail-Buchungs-Widget (book-reservations) intern fürs Origin/Ziel-
Autocomplete aufruft. Wenn wir sie haben, können wir eine Station direkt per
Station-ID setzen - ohne die fragile Dropdown-Klick-Selektion. Das ist die
robuste Grundlage für zuverlässige Automatisierung.

## Warum wir diesen Weg gehen (Kontext in drei Sätzen)

Wir haben den kompletten Interrail-Suchfluss knacken können und live das korrekte
Ergebnis erhalten (Paris Montparnasse -> Laval, Sa 05/09/2026, TGV 8087 13:40->14:55
direkt ab 12 EUR). ABER die Einmal-Zuverlässigkeit im skripteten Makro steht nicht:
Der Station-Commit über Dropdown-Klick ist intermittierend - das Vorschlags-Panel
zeigt teils STATISCHE/DEFAULT-Optionen statt echter Suchtreffer, und der Klick darauf
committet dann nicht (Feld-Readback bleibt leer). Genau diese Fragilität soll Option 1
an der Wurzel beseitigen: statt UI-Klicks die Station über die Such-API + ID setzen.

## Die zwei schon GELÖSTEN Probleme (nicht nochmal anfassen)

1. Shadow-DOM-Feld-Füllen: `fill-form-cdp` skipped alle Shadow-Felder -> FIX:
   das 'ok'-Signal des Shadow-Fill-Scripts wurde falsch geparst
   (json.Unmarshal auf nackten String statt Objekt). Commit d15304f, verifiziert
   live: "cdp-filled 2, skipped 0". Nicht mehr anfassen.
2. Autocomplete-Rezept (UI-gestützt, funktioniert interaktiv): trusted tippen
   (press, CDP Input) öffnet das Panel, trusted mouse_click auf die Option
   committet. Siehe Skill roderik-goja-automation, Abschnitt "interrail-search.js".

## Das konkrete Problem, das Option 1 löst

Im Makro/interaktiv intermittierend:
- Origin/Ziel werden per trusted tippen befüllt, das Panel
  (.location-suggestions button[role=option]) zeigt aber manchmal Optionen,
  die NICHT zum Getippten passen (wirkt wie eine statische/Default-Liste,
  z.B. "Paris Montparnasse" taucht auf, Wert bleibt aber leer).
- Der trusted mouse_click auf so eine Option committet die Station dann nicht.
- Feld-Readback (cl-input#origin shadowRoot input.value) ist UNZUVERLÄSSIG:
  liest oft "" obwohl eine Station gesetzt scheint.
- Zusätzlich: "Location settings"-Gate-Modal (cl-modal) fängt nach dem
  Seiten-Load alle Eingaben ab -> UNBEDINGT press("Escape") direkt nach
  Widget-Bereit senden, bevor irgendetwas getippt wird.

## Ziel von Option 1 (konkret)

Finde den Endpoint, den das Widget beim Tippen in Origin/Ziel anspricht
(station-autocomplete). Dann:
1. Per curl reproduzieren: q=Paris -> JSON mit Stationen + IDs. Erwartet
   Paris Montparnasse -> ID 108799999.
2. Prüfen, ob es der gleiche api.timetable.eurail.com-Host ist oder ein
   anderer (api.interrail.eu, api.eurail.com, ...).
3. Wenn wir die ID injizieren können (z.B. auf dem Feld-Element oder im
   Suchformular-State), ist die fragile Dropdown-Klick-Selektion eliminiert.

## Bekannte Station-IDs (aus Skill interrail-train-automation, verifiziert)

- Paris Montparnasse = 108799999
- Paris Est = 8711300
- Laval = 8747840
- Vöhringen = 8002239
- Ulm = 8029103
- Stuttgart = 8029034
- Karlsruhe = 8014228

## Wie man den Endpoint findet (Netzwerk-Logging in Roderik)

Die goja-Makro-Engine hat Netzwerk-Globals (Actions): network_set_logging,
network_list, network_save. Ablauf:
1. Daemon starten (siehe Quickstart unten).
2. open("https://www.interrail.eu/en/book-reservations"), dann:
   press("Escape") (Modal!), Fokus auf cl-input#origin setzen, dann trusted
   ein Fragment tippen ("Par"), WÄHREND das Netzwerk-Logging an ist.
3. network_list (Filter XHR) / network_save -> den Request auf die
   station-search-API finden, URL + Query-Parameter + Response notieren.
4. Response per curl direkt abfragen und die JSON-Struktur + IDs prüfen.

Hinweis: NUR trusted getippte Zeichen (press) lösen den echten Autocomplete-
Request aus. JS-dispatchEvent (isTrusted=false) tut das NICHT. Dieses
Verhalten, das uns heute den ganzen Fluss hinderte, ist hier nützlich: es
garantiert, dass ein getipptes Fragment einen echten Netzwerk-Request auslöst,
den wir abfangen können.

## Wann ist der Weg geschafft

- [ ] Station-Search-Endpoint identifiziert (URL + Parameter).
- [ ] curl liefert Paris Montparnasse + Laval mit korrekten IDs.
- [ ] Mechanismus bekannt, die Station (per ID) robust zu setzen, OHNE
      dropdown-Klick.
- [ ] Gehärtetes Makro läuft einmal durch und feuert SEARCH.

## Environment / Quickstart

Repo: /root/roderik (Branch master). Daemon-Binary: /root/roderik/roderik_linux.
Session: mcp-desktop (Desktop-Chrome, eingeloggtes Profil C:\temp\chrome-debug-profile).

```bash
# Daemon starten (frische Session), Hintergrund:
RODERIK_DESKTOP_MINIMIZED=1 RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1 \
  /root/roderik/roderik_linux agent-daemon --session mcp-desktop --desktop \
  --profile "C:\\temp\\chrome-debug-profile" 2>/tmp/roderik-desktop.log
# Warten: test -S /root/.config/roderik/agent/mcp-desktop.sock
CLI="/root/roderik/roderik_linux agent-client --session mcp-desktop"
```

Makro ausführen (Template interrail-search.js):
```bash
$CLI macro --code 'load_template("interrail-search", {FROM:"Paris", FROM_MATCH:"montparnasse", TO:"Laval", TO_MATCH:"laval", YYYY:"2026", MM:"09", DD:"05", MONTH_LABEL:"September 2026", MONTH_WORD:"September", DD_INT:"5"});'
```
Makro-Timeout ist 240s (gefixt, Commit ef4caef). Netzwerk-Globals: network_set_logging --enabled true, network_list, network_save.

## Wichtige Dateien / Skills

- /root/roderik/handoff-interrail-automation-2026-08-08.md — vorheriges Handoff
  (RESOLUTION des fill-form-cdp-Bugs, Verlauf, DOM-Struktur der Seite).
- /root/.hermes/skills/devops/roderik-goja-automation/ — Makro-Engine + Templates.
  SKILL.md: Abschnitt "interrail-search.js / Rezept" mit dem funktionierenden
  UI-Rezept + Fallstricken (Modal, Readback, station-commit).
  templates/interrail-search.js: gehärtetes Makro (Escape + Verify/Retry).
- /root/.hermes/skills/productivity/interrail-train-automation/ — API-Methode
  (api.timetable.eurail.com/v2/timetable), Station-IDs, Lokalzeit-Konvention.
- /root/.hermes/skills/devops/roderik-form-automation/ — PITFALL zur
  Clarity-Shadow-Combobox (fill-form-cdp reicht nicht für Autocomplete-Commit).

## DOM-Fakten zum Widget (für den API-Jäger)

- Origin/Ziel: <cl-input id="origin|destination" aria-autocomplete="list"
  aria-controls="origin-suggestions|destination-suggestions">.
  Das echte Eingabefeld liegt im shadowRoot:
  cl-input#origin.shadowRoot.querySelector("input") (placeholder "Where from?"/"Where to?").
- Vorschlags-Panel (Light-DOM): .location-suggestions Listbox mit
  button[role=option] und einem .location-suggestion__text--matched-Span.
- Datum: cl-datepicker -> flatpickr-Kalender im shadowRoot (.flatpickr-day mit
  aria-label "September 5, 2026").
- SEARCH-Button: cl-button#search-button-results.
- Gate-Modal: cl-modal mit Text "Set your country to see which Passes...".

## Verlässliche Commit-Signale (statt Readback)

Feld-Readback (shadow input.value) ist unzuverlässig (liest oft ""). Zuverlässiger
Commit-Indikator: das Suggestion-Panel schließt (die getippte Option erscheint
nicht mehr als sichtbarer button[role=option]). Nutze das, wenn du Verifikation baust.
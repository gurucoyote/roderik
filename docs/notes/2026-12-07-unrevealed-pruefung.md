# unrevealed gegen roderik geprüft

Stand: 2026-12-07. Gelesen: github.com/smegg99/unrevealed, Klon im Scratch,
Commit vom selben Tag, 1684 Zeilen Go, MIT.

## Was unrevealed ist

Drei Teile in einem Paket:

1. Ein eigener Launcher (`launch_direct.go`): sucht Chrome, belegt einen freien
   Port, startet den Browser mit `--remote-debugging-port=<port>`, wartet auf
   `/json/version` und verbindet rod mit der dort genannten WebSocket-Adresse.
   Dazu ein zweiter Weg über einen gepatchten ChromeDriver
   (`launch_chromedriver.go`, `patcher*.go`).
2. Die Stealth-Schicht (`stealth.go`): sieben Skripte für
   `Page.addScriptToEvaluateOnNewDocument`, eine Flagliste
   (`disable-blink-features=AutomationControlled`, `no-first-run`,
   `no-default-browser-check`, `start-maximized`, `disable-infobars`) und eine
   Liste zu löschender Flags (`enable-automation`).
3. Beiwerk: `xvfb.go` (startet Xvfb), `minimal.go` (blockt CSS/Bilder über den
   Hijack-Router), `memory.go` (Speicherwerte über gopsutil).

## Kann roderik es als Abhängigkeit nehmen?

Nein, und die Gründe sind alle schon einmal bezahlt:

- Es hängt an `github.com/go-rod/rod v0.116.2`. Genau diese Bindung hat Stufe 2.1
  ersetzt (Ticket roderik-xie, abgeschlossen); go-rod ist aus go.mod und go.sum
  raus. Eine Abhängigkeit, die rod zurückbringt, macht den Umzug rückgängig.
- Roderiks Import-Guard (`internal/browserdriver/imports_test.go`) erlaubt
  direkte Treiberimporte nur für `proto` und `input`. unrevealed importiert
  `rod` in `unrevealed.go`, `minimal.go` und beiden Launchern.
- Die Kopplung ist klein, aber sie sitzt an mehreren Stellen: `rod.New()`
  (zweimal), ein eingebettetes `*rod.Browser`, `*rod.Page` (zweimal),
  `rod.HijackRouter` und `rod.Hijack`. Jede davon wäre ein zweiter CDP-Zugang
  neben `browserdriver`.
- Dazu kommen Abhängigkeiten, die wir nicht wollen: `gopsutil` für
  `memory.go`, rod's `leakless`-Launcher, und rods `proto` von 2024.

## Was daran wertvoll ist

Die Vektorliste und die Flags, nicht der Rahmen. Vergleich mit dem Patch, den
roderik seit roderik-jw6 hat (`internal/browserdriver/driver.go:130-148`):

roderik heute:
- `navigator.webdriver` auf undefined
- `window.chrome` und `chrome.runtime` als leere Objekte
- `navigator.languages` = de-DE, de, en
- `navigator.plugins` mit drei PDF-Einträgen
- `navigator.permissions.query` für notifications, mit Fallback auf das Original

unrevealed zusätzlich:
- Flag `--disable-blink-features=AutomationControlled` (Chrome-Ebene, wirkt
  auch ohne JS-Patch) und Löschen von `--enable-automation`
- `chrome.runtime` mit den Aufzählungswerten (OnInstalledReason, PlatformOs und
  weitere), nicht nur ein leeres Objekt
- `Function.prototype.toString` für gepatchte Funktionen auf "[native code]"
- WebGL `getParameter` 37445/37446 (Vendor/Renderer)
- `hardwareConcurrency`, `deviceMemory`, `maxTouchPoints`, `connection.rtt`
- Canvas-Rauschen in `toDataURL` und `toBlob`

Das sind die Lücken, die bei uns offen sind. Ob sie im konkreten Einsatz etwas
ändern, ist nicht gemessen; unser Smoke-Subtest prüft nur webdriver und
chrome.

## Was ich nicht übernehmen würde

- `navigator.languages = ['en-US','en']`: das widerspricht unserem de-DE und dem
  echten User-Agent einer deutschen Installation. Ein solcher Widerspruch ist
  selbst ein Merkmal.
- Die festen WebGL-Strings (`ANGLE (Intel, Intel(R) UHD Graphics 630, OpenGL
  4.5)`): auf einer Maschine mit Arc, NVIDIA oder llvmpipe entsteht damit ein
  neuer Widerspruch zum tatsächlichen Renderer. Wer den Vektor will, muss die
  Werte aus der laufenden Maschine lesen, nicht aus einer Konstante.
- Das Canvas-Rauschen: es verändert das gerenderte Bild. Das kollidiert mit
  Screenshot, PDF und dem DOM-Diff in roderik, und das übliche
  Doppel-Aufruf-Muster (`toDataURL` zweimal, Pixel vergleichen) enttarnt es
  zusätzlich.
- `Function.prototype.call` global umzubiegen ist invasiv, reihenfolgeabhängig
  (das Skript vergleicht `this` mit `permissions.query`, was nur stimmt, wenn
  der Permissions-Patch vorher lief) und selbst nachweisbar. Nur mit einem
  konkreten Fall und einer Messung.

## Lizenz

MIT erlaubt, Text und Copyright-Zeile zu übernehmen; dann gehören beide in
`THIRD_PARTY_NOTICES` samt Kennzeichnung der Änderungen. Ein Nachbau nach
Verhalten ist frei. Für die Flags ist es keine Frage (eine Zeile, kein
Urheberrecht an einer Chrome-Option); für die Skripte wäre es eine.

## Empfehlung

1. Zwei Flags in `LaunchOptions.chromeFlags()` aufnehmen:
   `disable-blink-features=AutomationControlled` und, falls gesetzt,
   `enable-automation` entfernen. Klein, mit dem bestehenden Flag-Test prüfbar.
2. Die JS-Vektoren (WebGL, hardware, canvas) als eigenes Ticket, mit Werten aus
   der laufenden Maschine und einer Messung als Abnahme (Fingerprint-Seite im
   headless Lauf, vorher/nachher). Ohne diese Messung ist jeder Vektor Glaube.
3. unrevealed nicht als Abhängigkeit, aber als Vorlage zitieren: Datei und
   Commit in den Ticket-Body, damit die nächste Sitzung nicht neu sucht.

## Nachtrag 2026-12-07: der Schalter steckt auch in wand selbst

Bei der Umsetzung von roderik-0mr gemessen: wand's Launcher legt
`--enable-automation` in seine Voreinstellungen
(`lib/launcher/launcher.go:135` im Modul, Version v0.1.0-rc.4). Eine
Flagliste allein hätte also nichts geändert; der Launcher muss den Schalter
zusätzlich löschen (`Launcher.Delete`). Beides ist jetzt drin, und der
Smoke-Subtest `webdriver-without-page-patch` zeigt den Unterschied am echten
Chrome: mit dem Schalter ist `navigator.webdriver === true` falsch, ohne ihn
wahr. Commit 981bfca.

## Grenzen dieser Prüfung

Gelesen, nicht gebaut: kein Go-Build gegen unrevealed, keine
Fingerprint-Messung, kein Lauf gegen CreepJS. Die Aussagen zu den Skripten sind
aus dem Quelltext, die zu roderiks Patch aus `driver.go`.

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

Hinweis: der Satz "keine Fingerprint-Messung" gilt nur für diese Prüfung; die
Messung für roderik-80j steht im nächsten Abschnitt.

## Messung 2026-12-07 (roderik-80j)

Messkopf: `internal/browserdriver/vectors_browser_test.go`, Test
`TestMeasureStealthVectors`, gated mit RODERIK_RUN_BROWSER_TESTS=1, headless,
Chrome 144.0.7559.132. Werte ohne und mit Seiten-Patch, gleicher Browser.

Was Chrome selbst meldet (ohne Patch):
- webdriver false (der Starts-Schalter tut es)
- languages en-US,en; locale en-US; Zeitzone Europe/Berlin
- hardwareConcurrency 22; deviceMemory undefined; maxTouchPoints 0
- plugins 5; window.chrome ein Objekt; permissions.query native
- Canvas stabil: 2290 Zeichen, zweimal identisch
- WebGL: gar kein Kontext in headless, getParameter liefert nichts

Entscheidung je Vektor, aus diesen Zahlen:
- WebGL (Vendor/Renderer): abgelehnt. In headless gibt es keinen Kontext, den
  man fälschen könnte; ein erfundener Intel-String wäre ein neuer Widerspruch.
  Auf dem Desktop hängt der echte Renderer dran.
- Hardware (cpu, mem, touch): abgelehnt. 22, undefined, 0 sind stimmig; ein
  erfundener Wert wäre eine Lüge ohne Nutzen.
- Canvas-Rauschen: abgelehnt. Das Bild ist deterministisch und zweimal gleich;
  Rauschen würde Screenshot, PDF und den Doppelaufruf-Vergleich brechen.
- Function.prototype.toString: abgelehnt. Statt die eigenen Patches zu
  verstecken, ist die Fläche jetzt kleiner.
- plugins: unser Patch hat 5 auf 3 geschrumpft, also einen echten Wert
  verfälscht. Override entfernt.
- languages: unser Patch setzte de-DE,de,en, während Intl auf en-US blieb; ein
  selbst gebauter Widerspruch. Override entfernt, echte Liste bleibt.
- permissions.query: unser Patch war wirkungslos (der echte Wert ist schon
  native), entfernt.
- webdriver: der Patch setzt jetzt nur noch, wenn der Wert wahr ist; bei false
  bleibt alles unberührt, damit kein eigenes Property den Patch verrät.

Nebenbefund, der mehr wert war als jeder neue Vektor: `Launch` rief
`NoDefaultDevice` nicht auf. Der Browser meldete
"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) ... Chrome/114.0.0.0" bei
navigator.platform "Linux x86_64" und einem echten Chrome 144. Jetzt:
"HeadlessChrome/144.0.0.0 ... X11; Linux x86_64".

Startfrage, inzwischen geklärt: der User-Agent trug in headless
"HeadlessChrome". Gemessen mit `TestMeasureHeadlessUserAgent` auf localhost
(UA-Client-Hints gibt es nur im sicheren Kontext):

- bare `--headless`: UA "HeadlessChrome/144.0.0.0", brands "Not(A:Brand/8
  Chromium/144", platform "Linux"
- `--headless=new`: identisch. Die neue Headless-Variante nimmt den Zusatz
  also nicht weg, der billige Weg fällt aus.
- `--user-agent=<echter UA>`: UA "Chrome/144.0.0.0"; brands und platform
  unverändert. Der Override verfälscht die Client Hints nicht.

Umsetzung: `headlessUserAgent` in `driver.go` baut den echten String aus
Plattform (linux/amd64, linux/arm64, windows/amd64, darwin/amd64, darwin/arm64)
und der Hauptversion aus `<bin> --version`; unbekannte Plattformen bekommen
keinen Override, weil ein falsches Plattform-Wort ein schlimmeres Merkmal wäre
als der Headless-Zusatz. Abnahme: `TestHeadlessUserAgentTemplate` (Vorlage),
`TestHeadlessUserAgentHasNoHeadlessMark` (echter Lauf, Client Hints müssen
bleiben), Rotnachweis geführt (Override entfernt, UA trägt wieder
HeadlessChrome).

Abnahme, die daraus wurde: `TestStealthPatchKeepsRealValues` vergleicht beide
Seiten über alle Werte und schlägt fehl, sobald der Patch einen echten Wert
ändert. Rotnachweis geführt: languages-Override wieder eingesetzt, Test rot mit
"de-DE,de,en gegen en-US,en".

## Nachtrag: der Desktop-Weg (2026-12-07, nach Martins Hinweis)

roderik hat zwei Wege. Der Daemon startet selbst, immer headless
(`daemon.go:3356`). Der Desktop-Modus startet nichts, er hängt sich per Attach
an den Chrome des Nutzers (`internal/desktop/desktop.go:624`). Die Messung oben
war nur der erste Weg; hier der zweite.

Desktop-nah gemessen: ein Chromium von Hand gestartet, ohne unsere Flags, mit
`--remote-debugging-port=0`, dann `Attach` über die `DevToolsActivePort`-Datei.
Ergebnis:
- navigator.webdriver ist true. Ein Chrome mit offenem Debug-Port behauptet
  das von sich aus. Genau dafür ist der Seiten-Patch da, und der neue
  "nur wenn wahr"-Griff tut es: im Stealth-Page dann undefined statt true,
  sonst bleibt alles, wie es ist.
- User-Agent echt, kein Macintosh, kein HeadlessChrome (mit Fenster).
- Alle anderen Werte bleiben durch den Patch unberührt; Abnahme ist
  `TestAttachKeepsDesktopBrowserIntact`, Rotnachweis geführt (webdriver-Block
  entfernt, Test rot).
- WebGL war in dieser Umgebung nicht verfügbar, auch ohne unsere Flags; das
  liegt am Chromium unter WSLg, nicht an roderik.

Was der Start-Weg dadurch als Unterschied zeigt, alles aus unseren Flags:
- headless trägt der User-Agent "HeadlessChrome", mit Fenster nicht.
- WebGL fehlt komplett, solange `disable-gpu` gesetzt ist. Gemessen: ohne
  `disable-gpu` hat auch headless WebGL, Renderer "ANGLE (Google, Vulkan 1.3.0
  (SwiftShader Device (Subzero)), SwiftShader driver)". Eine Seite kann ein
  fehlendes WebGL feststellen; SwiftShader ist zwar auch ein Merkmal, aber
  ein selteneres.
- Bildschirmgröße kommt aus dem Display (headless 800x600, mit Fenster
  1920x1200).

Für die Vektorentscheidung ändert das nichts, es bestätigt sie: auf dem
Desktop liegen echte Werte vor, und die gehören nicht gefälscht. Neu ist nur,
dass unser Start zwei Dinge vom echten Chrome unterscheidet (UA-Zusatz,
WebGL), und das sind Startfragen, keine JS-Vektoren.

## roderik-5hm: disable-gpu gemessen und entfernt

Messstand: `internal/browserdriver/gpu_bench_browser_test.go`, Test
`TestMeasureGPUImpact`, gated, headless, gleiche Last in beiden Armen
(20 Seiten mit 40 Canvas-Rechtecken und `toDataURL`), je drei Läufe pro Arm,
zwei Messreihen an diesem Tag, Median:

- mit `--disable-gpu`: Start 795 ms / 667 ms, CPU 6020 ms / 15090 ms
- ohne `--disable-gpu`: Start 707 ms / 608 ms, CPU 5660 ms / 5150 ms

Beide Reihen zeigen dieselbe Richtung: der Schalter kostet Zeit und CPU und
nimmt dafür WebGL weg. Das Argument, ohne GPU beschleunige `--disable-gpu`,
hat sich hier nicht bestätigt; der Software-Pfad ist so oder so SwiftShader.

Entscheidung: Flag aus `chromeFlags()` entfernt. Abnahme:
`TestHeadlessHasWebGL` verlangt einen Kontext in headless; Rotnachweis geführt
(Flag zurück, Test rot mit "glVendor=none renderer=none"), und
`TestLaunchOptionsFlagsDefaults` verbietet das Flag jetzt ausdrücklich.
Gemessener Renderer: "ANGLE (Google, Vulkan 1.3.0 (SwiftShader Device
(Subzero)), SwiftShader driver)".

Grenze: gemessen ohne GPU (WSL-Chromium). Auf einem Host mit echtem DRI-Pfad
kann der Unterschied anders aussehen; dann gilt dieselbe Messung erneut.

# Fortschritt: Browser-Treiber (Entkopplung, wand, Altlasten)

Stand: 2026-11-16 21:05

## Stufe 1 - abgeschlossen

- [x] roderik-o7w Import-Guard. Rot mit 21 Dateien gesehen, dann grün.
      proto und input sind ausgenommen: CDP-Konstanten, keine Treiberlogik.
- [x] roderik-zn1 Adapterpaket internal/browserdriver mit Typaliasen,
      Launch, Attach, LookPath, NewPage. Sechs Unit-Tests.
- [x] roderik-2gt Call-Sites umgestellt: browser, markdown, snapshot,
      daemon (settle, console, dialog, network, daemon), desktop, cmd.
      Launch und Attach kommen jetzt aus dem Adapter. Commit 5707307.
- [x] roderik-6ja Smoke-Suite, sechs Pfade, scripts/browser-smoke.sh.
- [x] roderik-0l8 Messung in docs/notes/2026-11-16-rod-kopplung.md.

## Stufe 2 - teilweise abgeschlossen

- [x] roderik-xie Import-Tausch auf wand rc.4, Commit 37f191c. go-rod und
      go-rod/stealth sind aus go.mod und go.sum verschwunden, lazyjson ersetzt
      gson, x/sys steigt 0.27.0 auf 0.30.0 als Nebenwirkung.
- [x] roderik-jw6 stealth als eigener Patch, Commit cd205ac. Anwendung über
      EvalOnNewDocument statt der 187k-Zeichen-Nutzlast; Subtest prüft
      navigator.webdriver und window.chrome.
- [ ] roderik-p8o Device und Attach. Attach behält NoDefaultDevice; echter
      Windows-Anhang hier nicht prüfbar, offen bis Test an Martins Rechner.
- [ ] roderik-4qv Navigate erst nach Document-Commit. wand-Verhalten, im Smoke
      indirekt gedeckt (Navigation, Klick, Netzwerk), aber nicht als eigener Fall.
- [ ] roderik-y55 Fehler-Matching auf wand-Texte prüfen.
- [ ] roderik-w00 Abnahme Stufe 2.

## Stufe 3 - offen

- [ ] roderik-4jy rebound messen
- [ ] roderik-5ad rebound bauen
- [ ] roderik-5jm JS-Helper
- [ ] roderik-zto Pin-Politik

## Build-Status

- `go build ./...` - PASS
- `go vet ./...` - PASS
- `go test ./...` - PASS mit `TMPDIR=/tmp`; der lange Scratch-Pfad bricht den
  Unix-Socket-Test in `internal/agent/client` ("bind: invalid argument").
- `scripts/browser-smoke.sh` - 6/6 grün in 1,6 s gegen Chromium.
- CLI-Kette am gebauten Binary - open example.com, snapshot (@e1 link),
  click @e1, danach snapshot auf iana.org. Alles grün.

## Befunde

- rods Launcher panikt bei Flag-Namen mit "=". Der Adapter gibt deshalb
  Name/Wert-Paare weiter; Regressionstest vorhanden.
- Der Import-Guard verbietet go-rod auch im Testcode; deshalb sind alle
  Testdateien mit umgestellt und go-rod ist wirklich aus dem Modul.
- Der SSRF-Guard blockt file:// und 127.0.0.1. Lokale Proben laufen deshalb
  über den httptest-Server im Test, nicht über die CLI.
- Commit 5707307 trägt zusätzlich Desktop-Arbeit, die schon vor der Sitzung
  uncommittet war (desktop.go, probe_configured_port_test.go, tab_flood_test.go).

## Nächster Task

roderik-y55 (Fehler-Matching), weil sie ohne Windows-Chrome prüfbar ist.
Danach roderik-p8o an Martins Rechner.

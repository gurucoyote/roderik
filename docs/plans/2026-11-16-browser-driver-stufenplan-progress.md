# Fortschritt: Browser-Treiber (Entkopplung, wand, Altlasten)

Stand: 2026-11-16 20:02

## Abgeschlossen

- [x] roderik-o7w Stufe 1.2 Import-Guard. Rot gesehen mit 21 Dateien, jetzt grün.
      proto und input sind ausgenommen: CDP-Konstanten, keine Treiberlogik.
- [x] roderik-zn1 Stufe 1.3 Adapterpaket internal/browserdriver mit Typaliasen,
      Launch, Attach, LookPath, NewPage. Sechs Unit-Tests.
- [x] roderik-2gt Stufe 1.4 Call-Sites umgestellt: browser, markdown, snapshot,
      daemon (settle, console, dialog, network, daemon), desktop, cmd.
      Launch und Attach kommen jetzt aus dem Adapter.

## Noch offen

- [ ] roderik-0l8 Stufe 1.1 Messung festschreiben (startklar, klein)
- [ ] roderik-6ja Stufe 1.5 Smoke-Suite (startklar)
- [ ] roderik-xie Stufe 2.1 Import-Tausch auf wand (nach 6ja)
- [ ] roderik-p8o, roderik-4qv, roderik-jw6, roderik-y55 (nach xie)
- [ ] roderik-w00 Abnahme Stufe 2
- [ ] roderik-4jy, roderik-5ad, roderik-5jm, roderik-zto Stufe 3

## Build-Status

- `go build ./...` - PASS
- `go vet ./...` - PASS
- `go test ./...` - PASS, wenn TMPDIR kurz ist. `internal/agent/client` bindet
  Unix-Sockets; unter dem langen Scratch-TMPDIR scheitert `bind` mit
  "invalid argument", mit `TMPDIR=/tmp` grün.
- Browser-Integrationstests laufen nur mit `RODERIK_RUN_BROWSER_TESTS=1`, in
  diesem Lauf nicht gefahren.

## Befunde aus diesem Lauf

- rods Launcher panikt bei einem Flag-Namen mit "=". Der Adapter gibt deshalb
  Name/Wert-Paare weiter; Regressionstest vorhanden.
- Commit 5707307 trägt zusätzlich Desktop-Arbeit, die schon vor der Sitzung
  uncommittet war (desktop.go, probe_configured_port_test.go, tab_flood_test.go).

## Nächster Task

roderik-6ja (Smoke-Suite), weil sie die Vorher-Nachher-Probe für den wand-Umzug
ist und noch ohne wand laufen muss.

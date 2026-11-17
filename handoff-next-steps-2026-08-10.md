# Handoff: Offene Tasks nach Session 2026-08-10

Datum: 2026-08-10
Status: 4 Features implementiert, 7+ Tasks offen

---

## Was wurde heute implementiert

| Commit | Feature | Files |
|--------|---------|-------|
| ad9d940 | 5 Macro-Globals: type, fill, mouse_move, find_best, act | engine.go, engine_test.go |
| 617e93d | Dialog P0: Daemon-Dialog-Handler, dialog_auto() | dialog.go (neu), daemon.go, engine.go, engine_test.go |
| bac5062 | Console P1: Capture, console_enable/list() | console.go (neu), daemon.go, engine.go, engine_test.go |
| 82f6733 | Console P1.5: Auto-Capture bei Interaktionen | daemon.go, console.go, console_test.go (neu) |

**Architektur-Entscheidungen (wichtig für neue Session):**
- Alle neuen Features folgen dem `ensurePageXxxEvents`-Pattern aus `network.go`
- Session-scoped Buffer (keine globalen Variablen)
- Macro-Globals via `DispatchRequestUnlocked` → `responseToGojaValue`
- Delta-basierte Console-Capture (kein Clear, kein Race)

---

## Offen: Priorisiert

### P0 — Live-Test (kein Code, Verifikation)

**Ziel:** Die neuen Features gegen bahn.de oder interrail.eu live testen.

```js
// Test-Macro:
open('https://www.bahn.de');
settle(5000);
console_enable(true);
dialog_auto("reject");
click('@e5');  // Overlay schliessen
sleep(1000);
type('@e6', 'Illertissen');
sleep(2000);
var result = snapshot();
// Prüfen: result.console_errors sollte JS-Fehler zeigen
log(JSON.stringify(result));
```

**Erwartung:** `type` ist definiert (kein ReferenceError), Dialoge blockieren nicht, Console-Errors im Response sichtbar.

---

### P1 — Macro-Globals Phase 2: Tab/Session-Orchestrierung ✅ ERLEDIGT (Commit 3358ba8)

**Globals implementiert:** `pages()`, `use(indexOrTargetId)`, `close_tab(target)`, `bring_to_front()`

**Test-Hinweis (wichtig):** Die NoSession-Tests von use/close_tab/bring_to_front sind strikt (err!=nil + erwartete Fehlermeldung). `pages()` bleibt lax, weil `ensureBrowser` on-demand einen Browser startet und auch ohne aktive Session ok=true liefert — ein strikter err==nil-Fail würde pages() fälschlich brechen.

**Implementierungsmuster:** Gleiches Pattern wie click/press — `DispatchRequestUnlocked` wrapper. Referenz: ad9d940.

| Global | Daemon Action | Params |
|--------|--------------|--------|
| `pages()` | pages | — |
| `use(indexOrTargetId)` | use | index or targetId |
| `close_tab(target)` | close-tab | target |
| `bring_to_front(target?)` | bring-to-front | target (optional) |

**Files:** engine.go (4 globals), engine_test.go (globals list + 4 NoSession tests)

**Plan:** `/root/roderik/docs/plans/2026-08-10-macro-globals-phase1.md` (Abschnitt Phase 2)

---

### P1 — Dialog-Steuerung: dialog_list() + dialog_respond() ✅ ERLEDIGT (Commit ce745aa)

**Umgesetzt:**
- `dialog.go` erweitert: dialogEntry/dialogEventLog (Ring-Buffer 500), getSessionDialogLog, filterEntries, updateStatus, handleDialogList, handleDialogRespond. `dialog_auto("block")` ist jetzt funktional: blockierte Dialoge warten auf einen Channel, den `dialog_respond` bedient; 5-Minuten-Auto-Dismiss-TimeOut verhindert Hänger.
- `daemon.go`: Session-Felder DialogLog/dialogMu/dialogPending + dispatch cases "dialog-list"/"dialog-respond".
- Macro-Globals: `dialog_list(opts?)` ({status,limit,tail}), `dialog_respond(id, accept, text?)`.
- Tests: dialog_test.go (10 Unit-Tests), engine_test.go (2 Namen + 2 NoSession-Tests).

**FOLLOW-UP (Commit e595ad2 erledigt):** Der 5-Minuten-BlockTimeout ist jetzt konfigurierbar — `dialog_auto("block", {timeout: milliseconds})`, session-scoped (DialogBlockTimeoutMs, Default-Rückfall 5 min). Wiederholt erledigt.

**Minor (kosmetisch, nicht gefixed):** dialog_test.go:59/98/120 appenden duplizierte Test-IDs ("d1") — funktional irrelevant (keine ID-Lookup-Tests).

---

### P2 — Macro-Globals Phase 3: Debug/Edge ✅ ERLEDIGT (Commits b2327fe, da4526a)

**Globals implementiert:** `network_set_logging(enable)` (b2327fe), `capture_pdf(opts?)` + `cleanup()` (da4526a).

**P2 Phase 3 damit vollständig abgeschlossen.**

---

### P3 — Dialog/Console-Härtung (🕐 FÜR SPÄTER — nicht heute nötig)

- Dialog-Rate-Limiter (5/10s sliding window)
- Domain-Whitelist für Auto-Accept (Config-basiert)

**Begründung warum außen vor:** Sicherheitshärtung für ein lokales, nutzer-initiiertes Tool (kein öffentlicher Dienst). `dialog_auto("accept")` ist zudem opt-in pro Makro, der Blast-Radius also begrenzt. Kein konkreter Bedarf heute. Erledigt ist bereits der BlockTimeout-Teil dieser Stufe (e595ad2).

---

## Unabhängige Handoffs (kein Code bisher)

### Interrail-Automation

3 Handoff-Dateien im Repo-Root:
- `handoff-interrail-automation-2026-08-08.md` — Basis-Workflow
- `handoff-interrail-automation-option1-found-2026-08-09.md` — Station-Search-API gefunden
- `handoff-interrail-automation-option1-stations-api.md` — API-Details

Status: Recherche abgeschlossen. API-Endpoint bekannt (`api.timetable.eurail.com/v2/locations`). Station-IDs dokumentiert. Nächster Schritt: goja-Makro bauen.

### Bahn.de-Automation

- `bahn-de-automation-plan.md` — Plan
- `bugs-bahnde-2026-07-07.md` — Alle 4 Bugs gefixt

### Desktop-Occlusion-Fix

- `handoff-desktop-occlusion-fix-2026-08-10.md` — Chrome-Fenster im Hintergrund

---

## Implementierungs-Patterns (Referenz für neue Session)

### Neue Daemon-Action hinzufügen
1. Handler in `daemon.go` oder neuem File (z.B. `dialog.go`)
2. `case "action-name":` in dispatch switch
3. Session-Felder falls nötig
4. `ensurePageXxxEvents` in ensurePage integrieren
5. Macro-Global in engine.go registrieren
6. TestRunGlobalsExist-Liste erweitern
7. NoSession-Test
Skill-Referenz: `roderik-daemon-action`

### Macro-Global Pattern
```go
vm.Set("name", func(call goja.FunctionCall) goja.Value {
    // Parse args
    params, _ := json.Marshal(map[string]any{...})
    req := protocol.Request{Version: 1, ID: "macro-name", Action: "name", Params: params}
    resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
    return responseToGojaValue(vm, resp, "name")
})
```

### Coder+Reviewer Workflow
- Plan schreiben → Coder dispatch (`[CODER]` goal, full code in context)
- Orchestrator: build + test verifizieren
- Reviewer dispatch (`[REVIEWER]` goal, 5 checks)
- Commit mit `git add` + `git commit`

### Build/Test Commands
```bash
cd /root/roderik
GOFLAGS=-mod=mod go test ./internal/macro/ -v -count=1
GOFLAGS=-mod=mod go test ./internal/agent/daemon/ -v -count=1
GOFLAGS=-mod=mod CGO_ENABLED=0 go build -o roderik_linux .
```

---

## Architektur-Referenz (Files + Zeilen)

| File | Was | Zeilen |
|------|-----|--------|
| `internal/agent/daemon/daemon.go` | Session struct, dispatch, ensurePage, dispatchRequestWithTrace | ~3100 |
| `internal/agent/daemon/network.go` | networkEventLog, ensurePageNetworkEvents | ~1000 |
| `internal/agent/daemon/console.go` | consoleEventLog (ring-buffer 500), handlers | ~240 |
| `internal/agent/daemon/dialog.go` | ensurePageDialogEvents, handleDialogAuto | ~110 |
| `internal/macro/engine.go` | registerGlobals (31 globals) | ~530 |
| `internal/macro/engine_test.go` | TestRunGlobalsExist, NoSession tests | ~340 |

---

## Pläne (docs/plans/)

| File | Inhalt |
|------|--------|
| `2026-08-10-macro-globals-phase1.md` | Phase 1-3 Plan für fehlende Macro-Globals |
| `2026-08-10-dialog-console-synthese.md` | 6-Linsen-Synthese für Dialog/Console |
| `2026-08-10-dialog-p0-plan.md` | P0 Dialog-Implementierungsplan |
| `2026-08-10-console-p1-plan.md` | P1 Console-Implementierungsplan |
| `2026-08-10-console-auto-capture-plan.md` | P1.5 Auto-Capture Plan |
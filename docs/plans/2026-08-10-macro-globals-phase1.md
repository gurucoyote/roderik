# Phase 1: Fehlende JS-Globals der goja-Makro-Engine (SPA-Kern)

> **For Hermes:** Use delegate-agent-loop skill to implement this plan task-by-task.

**Goal:** Fuenf neue Macro-Globals (`type`, `fill`, `mouse_move`, `find_best`, `act`) in die goja-Makro-Engine einbauen, die per `DispatchRequestUnlocked` die bestehenden Daemon-Handler aufrufen.

**Architecture:** Jedes Global folgt demselben Muster: Argumente parsen, `json.Marshal` zu einem `protocol.Request` mit passender Action, `daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)` aufrufen, Ergebnis via `responseToGojaValue` zurueckgeben. Keine direkten rod-Aufrufe im Macro-Package.

**Tech Stack:** Go 1.x, goja (JS VM), Roderik Daemon/Protocol

**TDD Discipline:** Jeder Task folgt RED-GREEN-REFACTOR. Kein Produktionscode ohne fehlschlagenden Test zuerst.

**Source:** /root/roderik/handoff-macro-globals-2026-08-10.md

---

## Architektur-Übersicht

```
internal/macro/engine.go (registerGlobals)  ←  NEUE Globals hier
        │
        │ DispatchRequestUnlocked(ctx, session, cfg, req)
        ▼
internal/agent/daemon/daemon.go (dispatch switch)
        │
        ├── case "type":        → handleType        (targetTextParams: target + text)
        ├── case "fill":        → handleFill         (targetTextParams: target + text)
        ├── case "mouse-move":  → handleMouseMove    (mouseMoveParams: x, y)
        ├── case "find-best":   → handleFindBest     (findBestParams: intent, scope)
        └── case "act":         → handleAct          (actParams: intent, scope)

internal/macro/engine_test.go:
  - TestRunGlobalsExist: Liste um 5 neue Namen erweitern
  - 5 neue Tests: pro Global ein No-Session-Fehlertest
```

## Task Breakdown

### Task 1: `type(target, text)` Global

**Objective:** `type` Global registrieren, das Daemon-Action "type" dispatched

**Files:**
- Modify: `internal/macro/engine.go` (nach `press`, vor `mouse_click`)
- Modify: `internal/macro/engine_test.go` (globals-Liste + neuer Test)

**Step 1: Test schreiben (RED)**

Test in `engine_test.go` vor `TestRunGlobalsExist` einfuegen:

```go
func TestTypeGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`type("@e1", "hello")`)
	if err == nil {
		t.Fatal("expected error for type() with no active page")
	}
}
```

Globals-Liste in `TestRunGlobalsExist` um `"type"` ergaenzen:
- In Zeile 154, nach `"press"` einfuegen: `"type",`

**Step 2: Test scheitern lassen**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -run TestTypeGlobalNoSession -v
```
Erwartet: FAIL — `ReferenceError: type is not defined`

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -run TestRunGlobalsExist -v
```
Erwartet: FAIL — `type: expected function, got undefined`

**Step 3: `type` Global implementieren (GREEN)**

In `engine.go`, nach dem `press`-Block (Zeile 248) einfuegen:

```go
	// type(target, text) → dispatch "type"
	vm.Set("type", func(call goja.FunctionCall) goja.Value {
		target := call.Argument(0).String()
		text := call.Argument(1).String()
		params, _ := json.Marshal(map[string]any{"target": target, "text": text})
		req := protocol.Request{Version: 1, ID: "macro-type", Action: "type", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "type")
	})
```

**Step 4: Tests muessen gruen sein**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -run "TestTypeGlobalNoSession|TestRunGlobalsExist" -v
```
Erwartet: beide PASS

**Step 5: Commit**

```bash
cd /root/roderik && git add internal/macro/engine.go internal/macro/engine_test.go
git commit -m "feat: add type() global to macro engine"
```

---

### Task 2: `fill(target, text)` Global

**Objective:** `fill` Global registrieren, das Daemon-Action "fill" dispatched

**Files:**
- Modify: `internal/macro/engine.go` (nach `type`, vor `mouse_click`)
- Modify: `internal/macro/engine_test.go` (globals-Liste + neuer Test)

**Step 1: Test schreiben (RED)**

```go
func TestFillGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`fill("@e1", "hello")`)
	if err == nil {
		t.Fatal("expected error for fill() with no active page")
	}
}
```

Globals-Liste: `"fill",` nach `"type",` einfuegen.

**Step 2: Test scheitern lassen**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -run TestFillGlobalNoSession -v
```
Erwartet: FAIL

**Step 3: `fill` Global implementieren (GREEN)**

In `engine.go`, nach dem `type`-Block einfuegen:

```go
	// fill(target, text) → dispatch "fill"
	vm.Set("fill", func(call goja.FunctionCall) goja.Value {
		target := call.Argument(0).String()
		text := call.Argument(1).String()
		params, _ := json.Marshal(map[string]any{"target": target, "text": text})
		req := protocol.Request{Version: 1, ID: "macro-fill", Action: "fill", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "fill")
	})
```

**Step 4: Tests muessen gruen sein**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -run "TestFillGlobalNoSession|TestRunGlobalsExist" -v
```
Erwartet: beide PASS

**Step 5: Commit**

```bash
cd /root/roderik && git add internal/macro/engine.go internal/macro/engine_test.go
git commit -m "feat: add fill() global to macro engine"
```

---

### Task 3: `mouse_move(x, y)` Global

**Objective:** `mouse_move` Global registrieren, das Daemon-Action "mouse-move" dispatched

**Files:**
- Modify: `internal/macro/engine.go` (nach `mouse_click`, vor `scroll_into_view`)
- Modify: `internal/macro/engine_test.go` (globals-Liste + neuer Test)

**Step 1: Test schreiben (RED)**

```go
func TestMouseMoveGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`mouse_move(100, 200)`)
	if err == nil {
		t.Fatal("expected error for mouse_move() with no active page")
	}
}
```

Globals-Liste: `"mouse_move",` nach `"mouse_click",` einfuegen.

**Step 2: Test scheitern lassen**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -run TestMouseMoveGlobalNoSession -v
```
Erwartet: FAIL

**Step 3: `mouse_move` Global implementieren (GREEN)**

In `engine.go`, nach dem `mouse_click`-Block (Zeile 265) einfuegen:

```go
	// mouse_move(x, y) → dispatch "mouse-move"
	vm.Set("mouse_move", func(call goja.FunctionCall) goja.Value {
		x := call.Argument(0).ToFloat()
		y := call.Argument(1).ToFloat()
		params, _ := json.Marshal(map[string]any{"x": x, "y": y})
		req := protocol.Request{Version: 1, ID: "macro-mouse-move", Action: "mouse-move", Params: params}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "mouse-move")
	})
```

**Step 4: Tests muessen gruen sein**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -run "TestMouseMoveGlobalNoSession|TestRunGlobalsExist" -v
```
Erwartet: beide PASS

**Step 5: Commit**

```bash
cd /root/roderik && git add internal/macro/engine.go internal/macro/engine_test.go
git commit -m "feat: add mouse_move() global to macro engine"
```

---

### Task 4: `find_best(intent, opts?)` Global

**Objective:** `find_best` Global registrieren, das Daemon-Action "find-best" dispatched. `opts` ist ein optionales Object mit `scope`-Feld.

**Files:**
- Modify: `internal/macro/engine.go` (nach `detect_changes`, vor `content`)
- Modify: `internal/macro/engine_test.go` (globals-Liste + neuer Test)

**Step 1: Test schreiben (RED)**

```go
func TestFindBestGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`find_best("click")`)
	if err == nil {
		t.Fatal("expected error for find_best() with no active page")
	}
}
```

Globals-Liste: `"find_best",` nach `"detect_changes",` einfuegen.

**Step 2: Test scheitern lassen**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -run TestFindBestGlobalNoSession -v
```
Erwartet: FAIL

**Step 3: `find_best` Global implementieren (GREEN)**

In `engine.go`, zwischen `detect_changes` und `content` einfuegen:

```go
	// find_best(intent, opts?) → dispatch "find-best"
	vm.Set("find_best", func(call goja.FunctionCall) goja.Value {
		intent := call.Argument(0).String()
		params := map[string]any{"intent": intent}
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if s := opts.Get("scope"); !goja.IsUndefined(s) {
				params["scope"] = s.String()
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-find-best", Action: "find-best", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "find-best")
	})
```

**Step 4: Tests muessen gruen sein**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -run "TestFindBestGlobalNoSession|TestRunGlobalsExist" -v
```
Erwartet: beide PASS

**Step 5: Commit**

```bash
cd /root/roderik && git add internal/macro/engine.go internal/macro/engine_test.go
git commit -m "feat: add find_best() global to macro engine"
```

---

### Task 5: `act(intent, opts?)` Global

**Objective:** `act` Global registrieren, das Daemon-Action "act" dispatched. `opts` ist ein optionales Object mit `scope`-Feld.

**Files:**
- Modify: `internal/macro/engine.go` (nach `find_best`, vor `content`)
- Modify: `internal/macro/engine_test.go` (globals-Liste + neuer Test)

**Step 1: Test schreiben (RED)**

```go
func TestActGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	_, err := r.Run(`act("click")`)
	if err == nil {
		t.Fatal("expected error for act() with no active page")
	}
}
```

Globals-Liste: `"act",` nach `"find_best",` einfuegen.

**Step 2: Test scheitern lassen**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -run TestActGlobalNoSession -v
```
Erwartet: FAIL

**Step 3: `act` Global implementieren (GREEN)**

In `engine.go`, nach `find_best`, vor `content` einfuegen:

```go
	// act(intent, opts?) → dispatch "act"
	vm.Set("act", func(call goja.FunctionCall) goja.Value {
		intent := call.Argument(0).String()
		params := map[string]any{"intent": intent}
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if s := opts.Get("scope"); !goja.IsUndefined(s) {
				params["scope"] = s.String()
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-act", Action: "act", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "act")
	})
```

**Step 4: Tests muessen gruen sein**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -run "TestActGlobalNoSession|TestRunGlobalsExist" -v
```
Erwartet: beide PASS

**Step 5: Commit**

```bash
cd /root/roderik && git add internal/macro/engine.go internal/macro/engine_test.go
git commit -m "feat: add act() global to macro engine"
```

---

## Task 6: Build- und Full-Test-Verifikation

**Objective:** Sicherstellen, dass Build und alle Tests gruen sind

**Step 1: Alle Macro-Tests**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -v
```
Erwartet: ALLE Tests PASS (bestehende + 5 neue)

**Step 2: Daemon-Tests (keine Regression)**

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/agent/daemon/ -v
```
Erwartet: ALLE Tests PASS (keine Aenderungen an daemon)

**Step 3: Build**

```bash
cd /root/roderik && GOFLAGS=-mod=mod CGO_ENABLED=0 go build -o roderik_linux .
```
Erwartet: Build erfolgreich, Binary `roderik_linux` existiert mit aktuellem Timestamp

**Step 4: Commit**

```bash
cd /root/roderik && git add -A
git diff --cached --stat
git commit -m "chore: verify build and full test suite after Phase 1 globals"
```

---

## Summary Table

| Task | Name | TDD | ~LOC added |
|------|------|-----|------------|
| 1 | type(target, text) | ✅ | +13 code, +1 test global, +12 test func |
| 2 | fill(target, text) | ✅ | +9 code, +1 test global, +12 test func |
| 3 | mouse_move(x, y) | ✅ | +9 code, +1 test global, +12 test func |
| 4 | find_best(intent, opts?) | ✅ | +16 code, +1 test global, +12 test func |
| 5 | act(intent, opts?) | ✅ | +16 code, +1 test global, +12 test func |
| 6 | Build & Full Test | — | +0 code |

**Total: ~63 LOC engine.go, ~60 LOC engine_test.go = ~123 LOC**

## Dependencies

```
Task 1 (type) ─── unabhängig
Task 2 (fill) ─── unabhängig (braucht Task 1 nicht, aber selbes File)
Task 3 (mouse_move) ─── unabhängig
Task 4 (find_best) ─── unabhängig
Task 5 (act) ─── unabhängig
Task 6 (verify) ─── braucht Tasks 1-5

Alle Tasks 1-5 können sequentiell in beliebiger Reihenfolge laufen.
Empfohlen: 1→2→3→4→5 (wie im Plan), da jede Änderung die Globals-Liste
erweitert und Konflikte bei parallelem Edit vermieden werden.
```

## YAGNI

- Kein `close`, `sync`, `cleanup`, `ping`, `bring_to_front` als Globals — Phase 2/3
- Kein `capture_pdf`, `network_set_logging` — Phase 3
- Kein `fill-form` (fill_form_cdp existiert bereits)
- Keine neuen Daemon-Handler — alle existieren bereits
- Kein eigenes Retry/Error-Handling — `responseToGojaValue` + `retry()`-Global existieren

## Deferred

Phase 2 (Tab-/Session-Orchestrierung): `pages()`, `use(indexOrTargetId)`, `close_tab(target)`, `bring_to_front(target?)` — nur noetig wenn Makros mehrere Tabs brauchen.

Phase 3 (Debug/Edge): `capture_pdf(...)`, `network_set_logging(enable)`, `cleanup()` — niedrige Prioritaet.

## Verification (Live)

Nach Implementierung aller 5 Globals gegen bahn.de testen:

```js
open('https://www.bahn.de');
settle(5000);
type('@e5','Illertissen');  // sollte kein ReferenceError mehr werfen
sleep(2000);
snapshot();
```

Erwartung: `type` ist definiert, kein `ReferenceError`. Fehler wegen "no active page" sind OK im Unit-Test (Session hat keine Seite), aber im Live-Test mit echter Session muss der Daemon-Handler durchkommen.

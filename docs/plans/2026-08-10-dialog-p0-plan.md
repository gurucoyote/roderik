# P0: Dialog-Handler im Daemon + dialog_auto()

> **For Hermes:** Use delegate_task to implement.

**Goal:** Dialog-Handler im Daemon registrieren, der JS-Dialogs (alert/confirm/prompt) automatisch behandelt statt die Page blockieren zu lassen. Default-Policy: Reject. Makro-Global `dialog_auto(mode)` zum Umschalten.

**Architecture:** Neues File `internal/agent/daemon/dialog.go` mit Handler-Logik. Integration in `ensurePage` wie ensurePageNetworkEvents. Neue Daemon-Action `dialog-auto`. Macro-Global `dialog_auto(mode)` via DispatchRequestUnlocked.

**Source:** /root/roderik/docs/plans/2026-08-10-dialog-console-synthese.md

---

## Files

| Action | Path | Description |
|--------|------|-------------|
| CREATE | `internal/agent/daemon/dialog.go` | ensurePageDialogEvents + handleDialogAuto |
| MODIFY | `internal/agent/daemon/daemon.go` | Session fields, dispatch case, ensurePage call |
| MODIFY | `internal/macro/engine.go` | dialog_auto global |
| MODIFY | `internal/macro/engine_test.go` | globals list + NoSession test |

---

## Implementation (TDD per step)

### Step 1: dialog.go — ensurePageDialogEvents

CREATE `internal/agent/daemon/dialog.go`:

```go
package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// ensurePageDialogEvents registers a dialog handler that auto-responds
// to JavaScript dialogs (alert/confirm/prompt) using the session's dialog policy.
// Must be called after ensurePage, like ensurePageNetworkEvents.
func ensurePageDialogEvents(session *Session, page *rod.Page) {
	if session == nil || page == nil {
		return
	}
	id := pageIdentity{target: page.TargetID, session: session.ID}
	session.pageEventMu.Lock()
	if session.dialogEventReady && session.dialogEventID == id {
		session.pageEventMu.Unlock()
		return
	}
	session.dialogEventID = id
	session.dialogEventReady = true
	session.pageEventMu.Unlock()

	go page.EachEvent(func(e *proto.PageJavascriptDialogOpening) {
		policy := session.DialogPolicy
		if policy == "" {
			policy = "reject"
		}

		var accept bool
		var promptText string

		switch e.Type {
		case "alert":
			// alert cannot be rejected via CDP
			log.Printf("[DIALOG] alert auto-accepted: %s", e.Message)
			accept = true
		case "confirm":
			if policy == "accept" {
				accept = true
				log.Printf("[DIALOG] confirm auto-accepted: %s", e.Message)
			} else {
				log.Printf("[DIALOG] confirm rejected: %s", e.Message)
				accept = false
			}
		case "prompt":
			if policy == "accept" {
				accept = true
				promptText = e.DefaultPrompt
				log.Printf("[DIALOG] prompt auto-accepted (default=%q): %s", e.DefaultPrompt, e.Message)
			} else {
				log.Printf("[DIALOG] prompt cancelled: %s", e.Message)
				accept = false
			}
		default:
			log.Printf("[DIALOG] unknown type %q, auto-accepting: %s", e.Type, e.Message)
			accept = true
		}

		_ = proto.PageHandleJavaScriptDialog{
			Accept:     accept,
			PromptText: promptText,
		}.Call(page)
	})()
}
```

### Step 2: dialog.go — handleDialogAuto

ADD to `internal/agent/daemon/dialog.go`:

```go
// dialogAutoParams holds the parameters for the dialog-auto action.
type dialogAutoParams struct {
	Mode string `json:"mode"` // "accept", "reject", "block"
}

// handleDialogAuto sets the session-wide dialog auto-response policy.
func handleDialogAuto(req protocol.Request, session *Session, _ Config) protocol.Response {
	var params dialogAutoParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("dialog-auto params: %w", err))
	}
	if params.Mode != "" && params.Mode != "accept" && params.Mode != "reject" && params.Mode != "block" {
		return errorResponse(req.ID, fmt.Errorf("dialog-auto: invalid mode %q; valid: accept, reject, block", params.Mode))
	}
	if params.Mode != "" {
		session.DialogPolicy = params.Mode
	}
	return successResponse(req.ID, json.RawMessage(fmt.Sprintf(`{"mode":%q}`, session.DialogPolicy)))
}
```

### Step 3: daemon.go — Session fields

ADD to `Session` struct (near NetworkLog fields, after line ~100):
```go
	DialogPolicy      string // "accept", "reject", "block" — default "reject"
	dialogEventReady  bool
	dialogEventID     pageIdentity
```

### Step 4: daemon.go — dispatch case

ADD in dispatch switch (near network-set-logging, after line ~510):
```go
	case "dialog-auto":
		return handleDialogAuto(req, session, cfg)
```

### Step 5: daemon.go — ensurePage integration

ADD after ensurePageNetworkEvents call in ensurePage (there are 3 call sites, around lines 3037, 3055, 3074):

At each call site, ADD this line after `ensurePageNetworkEvents(session, page)`:
```go
			ensurePageDialogEvents(session, page)
```

There are THREE call sites. Use the exact surrounding context to find each. Example for the first call site:
```go
		ensurePageNetworkEvents(session, page)
		return page, nil
```
Change to:
```go
		ensurePageNetworkEvents(session, page)
		ensurePageDialogEvents(session, page)
		return page, nil
```

Repeat at all 3 `ensurePageNetworkEvents(session, page)` call sites in ensurePage.

### Step 6: macro/engine.go — dialog_auto global

ADD after `retry` global (after line 426, before `assert`):

```go
	// dialog_auto(mode?) → dispatch "dialog-auto"
	vm.Set("dialog_auto", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["mode"] = arg.String()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-dialog-auto", Action: "dialog-auto", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "dialog-auto")
	})
```

### Step 7: macro/engine_test.go — tests

ADD to TestRunGlobalsExist list (after "assert", before "now"):
```go
"dialog_auto",
```

ADD test function after TestActGlobalNoSession:

```go
func TestDialogAutoGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	result, err := r.Run(`dialog_auto("reject")`)
	if err != nil {
		t.Fatalf("dialog_auto() should not error with no active page: %v", err)
	}
	if result == nil || result["mode"] != "reject" {
		t.Errorf("expected mode=reject, got %v", result)
	}
}
```

Wait — dialog_auto dispatches to daemon which needs a page. But DialogPolicy is session-scoped — there's no page needed for setting a policy. Let's check...

Actually, `handleDialogAuto` doesn't call ensurePage — it only reads/writes session.DialogPolicy. So it should work without a page. The test should succeed.

### Step 8: Build & Test

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -v -count=1
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/agent/daemon/ -v -count=1
cd /root/roderik && GOFLAGS=-mod=mod CGO_ENABLED=0 go build -o roderik_linux .
```

DO NOT COMMIT. Hand off to reviewer.

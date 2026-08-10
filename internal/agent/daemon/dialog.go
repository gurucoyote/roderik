package daemon

import (
	"encoding/json"
	"fmt"
	"log"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"roderik/internal/agent/protocol"
)

// ensurePageDialogEvents registers a dialog handler that auto-responds
// to JavaScript dialogs (alert/confirm/prompt) using the session's dialog policy.
func ensurePageDialogEvents(session *Session, page *rod.Page) {
	if session == nil || page == nil {
		return
	}
	id := pageIdentity{target: page.TargetID, session: page.SessionID}

	session.mu.Lock()
	if session.dialogEventReady && session.dialogEventID == id {
		session.mu.Unlock()
		return
	}
	session.dialogEventReady = true
	session.dialogEventID = id
	session.mu.Unlock()

	go page.EachEvent(func(e *proto.PageJavascriptDialogOpening) {
		policy := session.DialogPolicy
		if policy == "" {
			policy = "reject"
		}

		var accept bool
		var promptText string

		switch e.Type {
		case "alert":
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

// dialogAutoParams holds the parameters for the dialog-auto action.
type dialogAutoParams struct {
	Mode string `json:"mode"`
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

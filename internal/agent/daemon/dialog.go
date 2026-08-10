package daemon

import (
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"roderik/internal/agent/protocol"
)

// dialogEntry captures a single JavaScript dialog event (alert/confirm/prompt).
// Status values: "pending" | "auto-accepted" | "auto-rejected" | "blocked" | "responded" | "auto-dismissed".
type dialogEntry struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Message       string `json:"message"`
	DefaultPrompt string `json:"default_prompt,omitempty"`
	URL           string `json:"url,omitempty"`
	TimestampMs   int64  `json:"timestamp_ms"`
	Status        string `json:"status"`
	Accepted      *bool  `json:"accepted,omitempty"`
	PromptText    string `json:"prompt_text,omitempty"`
}

// dialogEventLog is a ring-buffer of dialog entries, session-scoped.
type dialogEventLog struct {
	mu      sync.Mutex
	entries []dialogEntry
	max     int
	pos     int
}

const dialogDefaultMax = 500

func getSessionDialogLog(session *Session) *dialogEventLog {
	if session == nil {
		return nil
	}
	session.dialogMu.Lock()
	defer session.dialogMu.Unlock()
	if session.DialogLog == nil {
		session.DialogLog = &dialogEventLog{max: dialogDefaultMax}
	}
	return session.DialogLog
}

func (l *dialogEventLog) append(entry dialogEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) < l.max {
		l.entries = append(l.entries, entry)
	} else {
		l.entries[l.pos] = entry
		l.pos = (l.pos + 1) % l.max
	}
}

// snapshot returns entries in chronological order.
func (l *dialogEventLog) snapshot() []dialogEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.snapshotUnlocked()
}

func (l *dialogEventLog) snapshotUnlocked() []dialogEntry {
	if len(l.entries) < l.max {
		out := make([]dialogEntry, len(l.entries))
		copy(out, l.entries)
		return out
	}
	out := make([]dialogEntry, l.max)
	copy(out, l.entries[l.pos:])
	copy(out[l.max-l.pos:], l.entries[:l.pos])
	return out
}

func (l *dialogEventLog) filterEntries(status string, limit int, tail bool, offset int) ([]dialogEntry, int) {
	all := l.snapshot()

	var filtered []dialogEntry
	for _, e := range all {
		if status != "" && e.Status != status {
			continue
		}
		filtered = append(filtered, e)
	}

	total := len(filtered)
	if limit <= 0 || limit > 500 {
		limit = 50
	}

	if tail {
		start := total - limit
		if start < 0 {
			start = 0
		}
		return filtered[start:], total
	}

	if offset >= total {
		return nil, total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return filtered[offset:end], total
}

// updateStatus updates a dialog entry by ID, setting Accepted, PromptText, and Status.
// Returns true if the entry was found and updated.
func (l *dialogEventLog) updateStatus(id string, accepted bool, promptText string, status string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	for i := range l.entries {
		if l.entries[i].ID == id {
			a := accepted
			l.entries[i].Accepted = &a
			l.entries[i].PromptText = promptText
			l.entries[i].Status = status
			return true
		}
	}
	return false
}

// dialogRespondRequest is sent on the pending channel when a user responds to a blocked dialog.
type dialogRespondRequest struct {
	Accept     bool
	PromptText string
}

// ensurePageDialogEvents registers a dialog handler that records dialogs in the
// session's ring-buffer and responds based on the dialog policy. The "block" mode
// makes dialogs wait for a programmatic response via dialog_respond.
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

		timestampMs := time.Now().UnixNano()
		entryID := fmt.Sprintf("dialog-%d", timestampMs)

		if policy == "block" {
			ch := make(chan dialogRespondRequest)
			session.dialogMu.Lock()
			if session.dialogPending == nil {
				session.dialogPending = make(map[string]chan dialogRespondRequest)
			}
			session.dialogPending[entryID] = ch
			session.dialogMu.Unlock()

			getSessionDialogLog(session).append(dialogEntry{
				ID:            entryID,
				Type:          string(e.Type),
				Message:       e.Message,
				DefaultPrompt: e.DefaultPrompt,
				URL:           e.URL,
				TimestampMs:   time.Now().UnixMilli(),
				Status:        "blocked",
			})

			log.Printf("[DIALOG] blocked %s: %s (id=%s)", e.Type, e.Message, entryID)

			// Wait for a response or the configured block timeout (default 5 min)
			go func() {
				timeout := time.Duration(dialogDefaultBlockTimeoutMs) * time.Millisecond
				if session.DialogBlockTimeoutMs > 0 {
					timeout = time.Duration(session.DialogBlockTimeoutMs) * time.Millisecond
				}

				var accept bool
				var promptText string
				var status string

				select {
				case req := <-ch:
					accept = req.Accept
					promptText = req.PromptText
					status = "responded"
				case <-time.After(timeout):
					accept = false
					promptText = ""
					status = "auto-dismissed"
					log.Printf("[DIALOG] auto-dismissed %s (id=%s)", e.Type, entryID)
				}

				// Send the CDP response
				_ = proto.PageHandleJavaScriptDialog{
					Accept:     accept,
					PromptText: promptText,
				}.Call(page)

				// Update the log entry
				getSessionDialogLog(session).updateStatus(entryID, accept, promptText, status)

				// Clean up the pending channel
				session.dialogMu.Lock()
				delete(session.dialogPending, entryID)
				session.dialogMu.Unlock()
			}()
			return
		}

		// Non-block policy: auto-respond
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

		status := "auto-rejected"
		if accept {
			status = "auto-accepted"
		}
		a := accept
		getSessionDialogLog(session).append(dialogEntry{
			ID:            entryID,
			Type:          string(e.Type),
			Message:       e.Message,
			DefaultPrompt: e.DefaultPrompt,
			URL:           e.URL,
			TimestampMs:   time.Now().UnixMilli(),
			Status:        status,
			Accepted:      &a,
			PromptText:    promptText,
		})

		_ = proto.PageHandleJavaScriptDialog{
			Accept:     accept,
			PromptText: promptText,
		}.Call(page)
	})()
}

// dialogDefaultBlockTimeoutMs is the default auto-dismiss timeout for blocked dialogs.
const dialogDefaultBlockTimeoutMs = 5 * 60 * 1000 // 5 minutes

// dialogAutoParams holds the parameters for the dialog-auto action.
type dialogAutoParams struct {
	Mode      string `json:"mode"`
	TimeoutMs int    `json:"timeout_ms,omitempty"`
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
	if params.TimeoutMs > 0 {
		session.DialogBlockTimeoutMs = params.TimeoutMs
	}
	return successResponse(req.ID, json.RawMessage(fmt.Sprintf(`{"mode":%q,"timeout_ms":%d}`, session.DialogPolicy, session.DialogBlockTimeoutMs)))
}

// dialogListParams holds the parameters for the dialog-list action.
type dialogListParams struct {
	Status string `json:"status,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Tail   *bool  `json:"tail,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

// handleDialogList returns a list of recorded dialog entries with optional filtering.
func handleDialogList(req protocol.Request, session *Session, _ Config) protocol.Response {
	var params dialogListParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("dialog-list params: %w", err))
	}

	limit := params.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	tail := true
	if params.Tail != nil {
		tail = *params.Tail
	}

	log := getSessionDialogLog(session)
	if log == nil {
		result := map[string]any{
			"total":    0,
			"pending":  0,
			"limit":    limit,
			"tail":     tail,
			"offset":   params.Offset,
			"returned": 0,
			"has_more": false,
			"entries":  []dialogEntry{},
		}
		data, _ := json.Marshal(result)
		return successResponse(req.ID, data)
	}

	entries, total := log.filterEntries(params.Status, limit, tail, params.Offset)

	// Count pending + blocked
	pendingCount := 0
	allEntries := log.snapshot()
	for _, e := range allEntries {
		if e.Status == "pending" || e.Status == "blocked" {
			pendingCount++
		}
	}

	result := map[string]any{
		"total":    total,
		"pending":  pendingCount,
		"limit":    limit,
		"tail":     tail,
		"offset":   params.Offset,
		"returned": len(entries),
		"has_more": tail && len(entries) == limit && len(entries) < total,
		"entries":  entries,
	}
	data, _ := json.Marshal(result)
	return successResponse(req.ID, data)
}

// dialogRespondParams holds the parameters for the dialog-respond action.
type dialogRespondParams struct {
	DialogID   string `json:"dialog_id"`
	Accept     bool   `json:"accept"`
	PromptText string `json:"prompt_text,omitempty"`
}

// handleDialogRespond sends a response to a blocked dialog.
func handleDialogRespond(req protocol.Request, session *Session, _ Config) protocol.Response {
	var params dialogRespondParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("dialog-respond params: %w", err))
	}
	if params.DialogID == "" {
		return errorResponse(req.ID, fmt.Errorf("dialog-respond: dialog_id is required"))
	}

	session.dialogMu.Lock()
	ch, ok := session.dialogPending[params.DialogID]
	session.dialogMu.Unlock()

	if !ok {
		return errorResponse(req.ID, fmt.Errorf("dialog-respond: no pending dialog with id %q", params.DialogID))
	}

	// Non-blocking send to avoid panic if channel is closed
	select {
	case ch <- dialogRespondRequest{Accept: params.Accept, PromptText: params.PromptText}:
	default:
		return errorResponse(req.ID, fmt.Errorf("dialog-respond: dialog %q channel full or closed", params.DialogID))
	}

	data, _ := json.Marshal(map[string]any{
		"responded": true,
		"dialog_id": params.DialogID,
	})
	return successResponse(req.ID, data)
}

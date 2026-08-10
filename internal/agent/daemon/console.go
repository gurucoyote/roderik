package daemon

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"roderik/internal/agent/protocol"
)

// consoleEntry holds a single captured console message.
type consoleEntry struct {
	TimestampMs int64  `json:"timestamp_ms"`
	Level       string `json:"level"`
	Message     string `json:"message"`
}

// consoleEventLog is a ring-buffer of console entries, session-scoped.
type consoleEventLog struct {
	mu      sync.Mutex
	entries []consoleEntry
	max     int
	pos     int
}

const consoleDefaultMax = 500

func getSessionConsoleLog(session *Session) *consoleEventLog {
	if session == nil {
		return nil
	}
	session.consoleMu.Lock()
	defer session.consoleMu.Unlock()
	if session.ConsoleLog == nil {
		session.ConsoleLog = &consoleEventLog{max: consoleDefaultMax}
	}
	return session.ConsoleLog
}

func (l *consoleEventLog) append(entry consoleEntry) {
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
func (l *consoleEventLog) snapshot() []consoleEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.snapshotUnlocked()
}

func (l *consoleEventLog) snapshotUnlocked() []consoleEntry {
	if len(l.entries) < l.max {
		out := make([]consoleEntry, len(l.entries))
		copy(out, l.entries)
		return out
	}
	out := make([]consoleEntry, l.max)
	copy(out, l.entries[l.pos:])
	copy(out[l.max-l.pos:], l.entries[:l.pos])
	return out
}

func (l *consoleEventLog) filterEntries(level, contains string, limit int, tail bool, offset int) ([]consoleEntry, int) {
	all := l.snapshot()

	var filtered []consoleEntry
	for _, e := range all {
		if level != "" && e.Level != level {
			continue
		}
		if contains != "" && !strings.Contains(e.Message, contains) {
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

// consoleArgString extracts a string representation from a RuntimeRemoteObject.
func consoleArgString(page *rod.Page, arg *proto.RuntimeRemoteObject) string {
	if arg == nil {
		return "<nil>"
	}
	// Primitive values stored directly in the gson.JSON Value field.
	if arg.Value.Val() != nil {
		return fmt.Sprintf("%v", arg.Value.Val())
	}
	// Complex objects: serialize via CDP.
	if arg.ObjectID != "" {
		if j, err := page.ObjectToJSON(arg); err == nil {
			return j.JSON("", "")
		}
	}
	// Fallback to Description.
	if arg.Description != "" {
		return arg.Description
	}
	return fmt.Sprintf("[%s]", arg.Type)
}

// ensurePageConsoleEvents registers the console capture event listener.
func ensurePageConsoleEvents(session *Session, page *rod.Page) {
	if session == nil || page == nil {
		return
	}
	id := pageIdentity{target: page.TargetID, session: page.SessionID}
	session.pageEventMu.Lock()
	if session.consoleEventReady && session.consoleEventID == id {
		session.pageEventMu.Unlock()
		return
	}
	session.consoleEventID = id
	session.consoleEventReady = true
	session.pageEventMu.Unlock()

	go page.EachEvent(func(e *proto.RuntimeConsoleAPICalled) {
		if !session.ConsoleLoggingEnabled {
			return
		}
		var parts []string
		for _, arg := range e.Args {
			parts = append(parts, consoleArgString(page, arg))
		}
		msg := strings.Join(parts, " ")
		getSessionConsoleLog(session).append(consoleEntry{
			TimestampMs: time.Now().UnixMilli(),
			Level:       string(e.Type),
			Message:     msg,
		})
	})()
}

// getDeltaEntries returns console entries since the given timestamp.
func (l *consoleEventLog) getDeltaEntries(sinceMs int64) []consoleEntry {
	l.mu.Lock()
	defer l.mu.Unlock()

	all := l.snapshotUnlocked()
	var delta []consoleEntry
	for _, e := range all {
		if e.TimestampMs > sinceMs {
			delta = append(delta, e)
		}
	}
	return delta
}

// --- Handlers ---

func handleConsoleSetLogging(req protocol.Request, session *Session, _ Config) protocol.Response {
	var raw map[string]any
	if err := json.Unmarshal(req.Params, &raw); err != nil {
		return errorResponse(req.ID, fmt.Errorf("console-set-logging params: %w", err))
	}
	if v, ok := raw["enabled"]; ok {
		if b, ok := v.(bool); ok {
			session.ConsoleLoggingEnabled = b
		}
	}
	msg := "disabled"
	if session.ConsoleLoggingEnabled {
		msg = "enabled"
	}
	return successResponse(req.ID, json.RawMessage(
		fmt.Sprintf(`{"enabled":%t,"message":%q}`, session.ConsoleLoggingEnabled, msg)))
}

type consoleListParams struct {
	Level    string `json:"level,omitempty"`
	Contains string `json:"contains,omitempty"`
	Limit    int    `json:"limit,omitempty"`
	Tail     *bool  `json:"tail,omitempty"`
	Offset   int    `json:"offset,omitempty"`
}

func handleConsoleList(req protocol.Request, session *Session, _ Config) protocol.Response {
	var params consoleListParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("console-list params: %w", err))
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

	log := getSessionConsoleLog(session)
	if log == nil {
		result := map[string]any{
			"total":    0,
			"limit":    limit,
			"tail":     tail,
			"offset":   params.Offset,
			"returned": 0,
			"has_more": false,
			"entries":  []consoleEntry{},
		}
		data, _ := json.Marshal(result)
		return successResponse(req.ID, data)
	}
	entries, total := log.filterEntries(params.Level, params.Contains, limit, tail, params.Offset)

	result := map[string]any{
		"total":    total,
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

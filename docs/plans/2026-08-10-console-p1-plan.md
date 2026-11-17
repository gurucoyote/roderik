# P1: Console-Capture im Daemon

> **For Hermes:** delegate_task to implement. Pattern: copy network.go approach.

**Goal:** Console-Messages (console.log/error/warn/info/debug) im Daemon capturen via CDP Runtime.consoleAPICalled. Session-scoped Ring-Buffer (max 500). Default AUS. Actions: console-set-logging, console-list. Macro-Globals: console_enable(), console_list().

**Architecture:** Neues File `console.go` analog zu `network.go`. Integration in `ensurePage` analog zu `ensurePageNetworkEvents`. Ring-Buffer statt unbegrenztem Wachstum.

**Source:** /root/roderik/docs/plans/2026-08-10-dialog-console-synthese.md

---

## Files

| Action | Path | Description |
|--------|------|-------------|
| CREATE | `internal/agent/daemon/console.go` | consoleEventLog, ensurePageConsoleEvents, handleConsoleList, handleConsoleSetLogging |
| MODIFY | `internal/agent/daemon/daemon.go` | Session fields (2), dispatch cases (2), 3 ensurePage call sites |
| MODIFY | `internal/macro/engine.go` | console_list + console_enable globals |
| MODIFY | `internal/macro/engine_test.go` | globals list (2) + 2 NoSession tests |

---

## FILE 1: CREATE internal/agent/daemon/console.go

Imitate `network.go` structure but simpler (no multi-event lifecycle, no body fetching):

```go
package daemon

import (
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// consoleEntry holds a single captured console message.
type consoleEntry struct {
	TimestampMs int64  `json:"timestamp_ms"`
	Level       string `json:"level"`   // "log", "info", "warn", "error", "debug"
	Message     string `json:"message"` // formatted output from ObjectToJSON
}

// consoleEventLog is a ring-buffer of console entries, session-scoped.
type consoleEventLog struct {
	mu      sync.Mutex
	entries []consoleEntry
	max     int
	pos     int // next write position
	count   int // total entries written (for sequence numbering)
}

const consoleDefaultMax = 500

func getSessionConsoleLog(session *Session) *consoleEventLog {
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
	}
	l.pos = (l.pos + 1) % l.max
	if l.pos == 0 {
		l.pos = 0 // wrap
	}
	l.count++
}

// snapshot returns entries in chronological order (oldest first).
func (l *consoleEventLog) snapshot() []consoleEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) < l.max {
		out := make([]consoleEntry, len(l.entries))
		copy(out, l.entries)
		return out
	}
	// Ring buffer full: return from pos (oldest) wrapping around
	out := make([]consoleEntry, l.max)
	copy(out, l.entries[l.pos:])
	copy(out[l.max-l.pos:], l.entries[:l.pos])
	return out
}

// filterEntries applies level and contains filters, then applies limit/tail/offset.
func (l *consoleEventLog) filterEntries(level, contains string, limit int, tail bool, offset int) ([]consoleEntry, int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	all := l.snapshotUnlocked()

	// Filter
	var filtered []consoleEntry
	for _, e := range all {
		if level != "" && e.Level != level {
			continue
		}
		if contains != "" && !stringContains(e.Message, contains) {
			continue
		}
		filtered = append(filtered, e)
	}

	total := len(filtered)
	if limit <= 0 || limit > 500 {
		limit = 50
	}

	if tail {
		// Return newest N
		start := total - limit
		if start < 0 {
			start = 0
		}
		return filtered[start:], total
	}

	// Return from offset
	if offset >= total {
		return nil, total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return filtered[offset:end], total
}

// snapshotUnlocked returns entries without locking (caller must hold l.mu).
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

// stringContains is a simple substring check.
func stringContains(s, substr string) bool {
	return len(substr) > 0 && len(s) >= len(substr) && containsSubstring(s, substr)
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// ensurePageConsoleEvents registers the console capture event listener.
// Follows ensurePageNetworkEvents dedup pattern.
func ensurePageConsoleEvents(session *Session, page *rod.Page) {
	if session == nil || page == nil {
		return
	}
	id := pageIdentity{target: page.TargetID, session: session.ID}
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
		// Materialize args to strings immediately to avoid RemoteObject leaks
		var parts []string
		for _, arg := range e.Args {
			if arg.Value != nil {
				parts = append(parts, fmt.Sprintf("%v", arg.Value.Val()))
			} else {
				// Complex objects: try ObjectToJSON
				if j, err := page.ObjectToJSON(arg); err == nil {
					parts = append(parts, j)
				} else {
					parts = append(parts, "[Object]")
				}
			}
		}
		entry := consoleEntry{
			TimestampMs: time.Now().UnixMilli(),
			Level:       string(e.Type),
			Message:     joinParts(parts),
		}
		log := getSessionConsoleLog(session)
		log.append(entry)
	})()
}

func joinParts(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	if len(parts) == 1 {
		return parts[0]
	}
	result := parts[0]
	for _, p := range parts[1:] {
		result += " " + p
	}
	return result
}

// --- Handler functions ---

type consoleSetLoggingParams struct {
	Enabled bool     `json:"enabled"`
	Levels  []string `json:"levels,omitempty"`
}

func handleConsoleSetLogging(req protocol.Request, session *Session, _ Config) protocol.Response {
	var params consoleSetLoggingParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, fmt.Errorf("console-set-logging params: %w", err))
	}
	// If enabled field is present, apply it
	if req.Params != nil {
		// Check if "enabled" key exists in raw JSON
		var raw map[string]any
		if json.Unmarshal(req.Params, &raw) == nil {
			if _, ok := raw["enabled"]; ok {
				session.ConsoleLoggingEnabled = params.Enabled
			}
		}
	}
	msg := "console logging is "
	if session.ConsoleLoggingEnabled {
		msg += "enabled"
	} else {
		msg += "disabled"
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
	entries, total := log.filterEntries(params.Level, params.Contains, limit, tail, params.Offset)

	result := map[string]any{
		"total":  total,
		"limit":  limit,
		"tail":   tail,
		"offset": params.Offset,
		"returned": len(entries),
		"has_more": (tail && len(entries) == limit && len(entries) < total) || (!tail && params.Offset+len(entries) < total),
		"entries": entries,
	}

	data, _ := json.Marshal(result)
	return successResponse(req.ID, data)
}
```

## FILE 2: MODIFY internal/agent/daemon/daemon.go

A) ADD to Session struct, after DialogPolicy fields:

```go
	// Console
	ConsoleLog            *consoleEventLog
	ConsoleLoggingEnabled bool
	consoleMu             sync.Mutex
	consoleEventReady     bool
	consoleEventID        pageIdentity
```

B) ADD dispatch cases. Find "dialog-auto" case and add after:

```go
	case "console-set-logging":
		return handleConsoleSetLogging(req, session, cfg)
	case "console-list":
		return handleConsoleList(req, session, cfg)
```

C) ADD ensurePageConsoleEvents at all 3 ensurePageNetworkEvents call sites. Same pattern as dialog:
After `ensurePageDialogEvents(session, page)` add `ensurePageConsoleEvents(session, page)`. Find all 3 sites.

## FILE 3: MODIFY internal/macro/engine.go

ADD after dialog_auto block (near line 500):

```go
	// console_enable(enabled?) → dispatch "console-set-logging"
	vm.Set("console_enable", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			params["enabled"] = arg.ToBoolean()
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-console-set-logging", Action: "console-set-logging", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "console-enable")
	})

	// console_list(opts?) → dispatch "console-list"
	vm.Set("console_list", func(call goja.FunctionCall) goja.Value {
		params := map[string]any{}
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			opts := arg.ToObject(vm)
			if v := opts.Get("level"); !goja.IsUndefined(v) {
				params["level"] = v.String()
			}
			if v := opts.Get("contains"); !goja.IsUndefined(v) {
				params["contains"] = v.String()
			}
			if v := opts.Get("limit"); !goja.IsUndefined(v) {
				params["limit"] = v.ToInteger()
			}
			if v := opts.Get("tail"); !goja.IsUndefined(v) {
				tail := v.ToBoolean()
				params["tail"] = &tail
			}
		}
		jsonParams, _ := json.Marshal(params)
		req := protocol.Request{Version: 1, ID: "macro-console-list", Action: "console-list", Params: jsonParams}
		resp := daemon.DispatchRequestUnlocked(ctx, r.session, r.cfg, req)
		return responseToGojaValue(vm, resp, "console-list")
	})
```

## FILE 4: MODIFY internal/macro/engine_test.go

A) ADD to TestRunGlobalsExist list. After "dialog_auto", before "now":
```go
"console_enable", "console_list",
```

B) ADD test functions after TestDialogAutoGlobalNoSession:

```go
func TestConsoleEnableGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	result, err := r.Run(`console_enable(true)`)
	if err != nil {
		t.Fatalf("console_enable() should not error: %v", err)
	}
	if result == nil || result["enabled"] != true {
		t.Errorf("expected enabled=true, got %v", result)
	}
}

func TestConsoleListGlobalNoSession(t *testing.T) {
	session := &daemon.Session{}
	cfg := daemon.Config{}
	r := NewRunner(session, cfg)

	result, err := r.Run(`console_list()`)
	if err != nil {
		t.Fatalf("console_list() should not error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}
```

## BUILD & TEST

```bash
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/macro/ -v -count=1
cd /root/roderik && GOFLAGS=-mod=mod go test ./internal/agent/daemon/ -v -count=1
cd /root/roderik && GOFLAGS=-mod=mod CGO_ENABLED=0 go build -o roderik_linux .
```

DO NOT COMMIT. Hand off to reviewer.

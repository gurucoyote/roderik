# P1.5: Auto-Capture Console-Errors bei Interaktionen

> **For Hermes:** delegate_task to implement. KISS: ein Hook in dispatchRequestWithTrace.

**Goal:** Bei Interaktionen (click, fill, type, press, mouse-click) automatisch JS-Console-Errors in den Response anhängen, wenn Console-Logging enabled ist. Delta-basiert: nur Einträge seit letztem Snapshot.

**Architecture:** Ein Hook im `defer`-Block von `dispatchRequestWithTrace`. Keine Änderungen an einzelnen Handlern. Opt-in über bestehendes `ConsoleLoggingEnabled`-Flag.

**Source:** /root/roderik/docs/plans/2026-08-10-dialog-console-synthese.md

---

## Files

| Action | Path | Description |
|--------|------|-------------|
| MODIFY | `internal/agent/daemon/daemon.go` | Session field + dispatchRequestWithTrace hook |
| MODIFY | `internal/agent/daemon/console.go` | getDeltaEntries Methode |

---

## Implementation

### Step 1: Session field (daemon.go)

ADD to Session struct, after the ConsoleLog fields:

```go
	lastConsoleSnapshotMs int64 // timestamp of last console snapshot for delta tracking
```

### Step 2: Delta method (console.go)

ADD to console.go, after `snapshotUnlocked()`:

```go
// getDeltaEntries returns console entries since the given timestamp.
// Updates lastSnapshotMs to the newest entry's timestamp.
func (l *consoleEventLog) getDeltaEntries(sinceMs int64) []consoleEntry {
	l.mu.Lock()
	defer l.mu.Unlock()

	all := l.snapshotUnlocked()

	// Find entries after sinceMs
	var delta []consoleEntry
	for _, e := range all {
		if e.TimestampMs > sinceMs {
			delta = append(delta, e)
		}
	}
	return delta
}
```

### Step 3: Hook in dispatchRequestWithTrace (daemon.go)

FIND `dispatchRequestWithTrace` function (around line 2380). In its `defer` block, AFTER the existing `ResetPageBinding` logic and AFTER `resp` is finalized, ADD:

```go
	// Auto-capture console errors for interaction actions
	if session != nil && session.ConsoleLoggingEnabled {
		switch req.Action {
		case "click", "fill", "type", "press", "mouse-click":
			log := getSessionConsoleLog(session)
			delta := log.getDeltaEntries(session.lastConsoleSnapshotMs)
			// Update snapshot timestamp
			if len(delta) > 0 {
				session.lastConsoleSnapshotMs = delta[len(delta)-1].TimestampMs
			}
			// Filter to errors/warnings only (keep noise low)
			var errors []consoleEntry
			for _, e := range delta {
				if e.Level == "error" || e.Level == "warn" {
					errors = append(errors, e)
				}
			}
			if len(errors) > 0 {
				// Append to response data
				var data map[string]any
				if len(resp.Data) > 0 {
					json.Unmarshal(resp.Data, &data)
				}
				if data == nil {
					data = make(map[string]any)
				}
				data["console_errors"] = errors
				if enriched, err := json.Marshal(data); err == nil {
					resp.Data = enriched
				}
			}
		}
	}
```

Wait — `resp` might be returned by value from the handler call, not available in deferred context. Let's check the exact structure of `dispatchRequestWithTrace`...

ACTUALLY: Let me read the exact code first. The safe approach: modify `dispatchRequestWithTrace` to capture the response and enrich it. Read daemon.go around line 2380-2420 to see the exact signature and defer structure.

ALTERNATIVE SIMPLER APPROACH if resp is returned by value and not accessible in defer:
- Instead of modifying in defer, add the enrichment AFTER the handler call, before the return.
- Same logic, just inline instead of in defer.

### Step 4: No macro/test changes needed

This is purely a daemon-side enrichment. Macro globals don't change. No new tests needed at macro level (the console_enable/console_list tests already cover the console infrastructure).

BUT: we should verify existing tests pass and add a small unit test for getDeltaEntries.

### Step 5: Console.go test

CREATE `internal/agent/daemon/console_test.go`:

```go
package daemon

import (
	"testing"
	"time"
)

func TestConsoleEventLog_GetDeltaEntries(t *testing.T) {
	log := &consoleEventLog{max: 10}

	now := time.Now().UnixMilli()

	log.append(consoleEntry{TimestampMs: now - 200, Level: "log", Message: "old"})
	log.append(consoleEntry{TimestampMs: now - 100, Level: "error", Message: "err1"})
	log.append(consoleEntry{TimestampMs: now, Level: "error", Message: "err2"})

	// Delta since 150ms ago should only get the last 2
	delta := log.getDeltaEntries(now - 150)
	if len(delta) != 2 {
		t.Fatalf("expected 2 delta entries, got %d", len(delta))
	}
	if delta[0].Message != "err1" {
		t.Errorf("expected err1, got %s", delta[0].Message)
	}
}

func TestConsoleEventLog_GetDeltaEntriesEmpty(t *testing.T) {
	log := &consoleEventLog{max: 10}
	now := time.Now().UnixMilli()

	log.append(consoleEntry{TimestampMs: now - 100, Level: "log", Message: "old"})

	// Delta since now should be empty
	delta := log.getDeltaEntries(now)
	if len(delta) != 0 {
		t.Fatalf("expected 0 delta entries, got %d", len(delta))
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
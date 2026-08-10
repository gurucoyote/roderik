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

	delta := log.getDeltaEntries(now - 150)
	if len(delta) != 2 {
		t.Fatalf("expected 2 delta entries, got %d", len(delta))
	}
}

func TestConsoleEventLog_GetDeltaEntriesEmpty(t *testing.T) {
	log := &consoleEventLog{max: 10}
	now := time.Now().UnixMilli()

	log.append(consoleEntry{TimestampMs: now - 100, Level: "log", Message: "old"})

	delta := log.getDeltaEntries(now)
	if len(delta) != 0 {
		t.Fatalf("expected 0 delta entries, got %d", len(delta))
	}
}

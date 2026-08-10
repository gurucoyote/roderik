package daemon

import (
	"encoding/json"
	"testing"
	"time"

	"roderik/internal/agent/protocol"
)

func TestDialogEventLog_AppendSnapshot(t *testing.T) {
	log := &dialogEventLog{max: 10}
	now := time.Now().UnixMilli()

	log.append(dialogEntry{ID: "d1", TimestampMs: now - 200, Type: "alert", Message: "hello", Status: "auto-accepted"})
	log.append(dialogEntry{ID: "d2", TimestampMs: now - 100, Type: "confirm", Message: "are you sure?", Status: "auto-rejected"})
	log.append(dialogEntry{ID: "d3", TimestampMs: now, Type: "prompt", Message: "enter value", Status: "pending"})

	entries := log.snapshot()
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(entries))
	}
	if entries[0].ID != "d1" || entries[1].ID != "d2" || entries[2].ID != "d3" {
		t.Errorf("entries not in chronological order: got ids %v", []string{entries[0].ID, entries[1].ID, entries[2].ID})
	}
}

func TestDialogEventLog_RingOverflow(t *testing.T) {
	log := &dialogEventLog{max: 3}
	now := time.Now().UnixMilli()

	// Fill to capacity
	log.append(dialogEntry{ID: "d1", TimestampMs: now - 300, Status: "auto-accepted"})
	log.append(dialogEntry{ID: "d2", TimestampMs: now - 200, Status: "auto-rejected"})
	log.append(dialogEntry{ID: "d3", TimestampMs: now - 100, Status: "blocked"})

	// This should overwrite d1
	log.append(dialogEntry{ID: "d4", TimestampMs: now, Status: "pending"})

	entries := log.snapshot()
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries (ring capacity), got %d", len(entries))
	}

	// d1 should be gone; d2, d3, d4 remain in order
	if entries[0].ID != "d2" {
		t.Errorf("expected first entry d2, got %s", entries[0].ID)
	}
	if entries[1].ID != "d3" {
		t.Errorf("expected second entry d3, got %s", entries[1].ID)
	}
	if entries[2].ID != "d4" {
		t.Errorf("expected third entry d4, got %s", entries[2].ID)
	}
}

func TestDialogEventLog_FilterEntries_NoFilter(t *testing.T) {
	log := &dialogEventLog{max: 10}
	now := time.Now().UnixMilli()

	for i := 0; i < 5; i++ {
		log.append(dialogEntry{ID: "d1", TimestampMs: now + int64(i*100), Status: "pending"})
	}

	entries, total := log.filterEntries("", 50, true, 0)
	if total != 5 {
		t.Fatalf("expected total=5, got %d", total)
	}
	if len(entries) != 5 {
		t.Fatalf("expected 5 entries, got %d", len(entries))
	}
}

func TestDialogEventLog_FilterEntries_StatusFilter(t *testing.T) {
	log := &dialogEventLog{max: 10}
	now := time.Now().UnixMilli()

	log.append(dialogEntry{ID: "d1", TimestampMs: now - 400, Status: "pending"})
	log.append(dialogEntry{ID: "d2", TimestampMs: now - 300, Status: "blocked"})
	log.append(dialogEntry{ID: "d3", TimestampMs: now - 200, Status: "auto-accepted"})
	log.append(dialogEntry{ID: "d4", TimestampMs: now - 100, Status: "auto-rejected"})
	log.append(dialogEntry{ID: "d5", TimestampMs: now, Status: "pending"})

	entries, total := log.filterEntries("pending", 50, true, 0)
	if total != 2 {
		t.Fatalf("expected total=2 (filtered pending count), got %d", total)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 pending entries, got %d", len(entries))
	}
	if entries[0].Status != "pending" || entries[1].Status != "pending" {
		t.Errorf("expected both entries to have status=pending, got %q, %q", entries[0].Status, entries[1].Status)
	}
}

func TestDialogEventLog_FilterEntries_Tail(t *testing.T) {
	log := &dialogEventLog{max: 10}
	now := time.Now().UnixMilli()

	for i := 0; i < 10; i++ {
		log.append(dialogEntry{ID: "d1", TimestampMs: now + int64(i*100), Status: "auto-accepted"})
	}

	// tail=true, limit=3 → last 3 entries
	entries, total := log.filterEntries("", 3, true, 0)
	if total != 10 {
		t.Fatalf("expected total=10, got %d", total)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries (tail), got %d", len(entries))
	}
	// last entry should be the 10th one
	if entries[2].TimestampMs != now+int64(900) {
		t.Errorf("expected last entry timestamp %d, got %d", now+900, entries[2].TimestampMs)
	}
}

func TestDialogEventLog_FilterEntries_Offset(t *testing.T) {
	log := &dialogEventLog{max: 10}
	now := time.Now().UnixMilli()

	for i := 0; i < 10; i++ {
		log.append(dialogEntry{ID: "d1", TimestampMs: now + int64(i*100), Status: "auto-accepted"})
	}

	// tail=false, offset=5, limit=3 → entries at index 5,6,7
	entries, total := log.filterEntries("", 3, false, 5)
	if total != 10 {
		t.Fatalf("expected total=10, got %d", total)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(entries))
	}
	if entries[0].TimestampMs != now+int64(500) {
		t.Errorf("expected first entry timestamp %d, got %d", now+500, entries[0].TimestampMs)
	}
}

func TestDialogEventLog_FilterEntries_LimitCap(t *testing.T) {
	log := &dialogEventLog{max: 10}
	now := time.Now().UnixMilli()

	for i := 0; i < 5; i++ {
		log.append(dialogEntry{ID: "d1", TimestampMs: now + int64(i*100), Status: "auto-accepted"})
	}

	// limit=0 should default to 50
	entries, total := log.filterEntries("", 0, true, 0)
	if total != 5 {
		t.Fatalf("expected total=5, got %d", total)
	}
	if len(entries) != 5 {
		t.Fatalf("expected 5 entries, got %d", len(entries))
	}
}

func TestGetSessionDialogLog_LazyInit(t *testing.T) {
	session := &Session{}
	log := getSessionDialogLog(session)
	if log == nil {
		t.Fatal("getSessionDialogLog returned nil")
	}
	if session.DialogLog != log {
		t.Error("session.DialogLog not set to returned log")
	}

	// Second call should return same instance
	log2 := getSessionDialogLog(session)
	if log2 != log {
		t.Error("second call returned different instance")
	}
}

func TestGetSessionDialogLog_NilSession(t *testing.T) {
	log := getSessionDialogLog(nil)
	if log != nil {
		t.Error("expected nil for nil session")
	}
}

func TestDialogEventLog_UpdateStatus(t *testing.T) {
	log := &dialogEventLog{max: 10}
	now := time.Now().UnixMilli()

	log.append(dialogEntry{ID: "dialog-1", TimestampMs: now, Type: "alert", Status: "blocked"})
	log.append(dialogEntry{ID: "dialog-2", TimestampMs: now + 100, Type: "confirm", Status: "pending"})

	// Update dialog-1
	updated := log.updateStatus("dialog-1", true, "my answer", "responded")
	if !updated {
		t.Fatal("updateStatus should return true for existing ID")
	}

	entries := log.snapshot()
	var found *dialogEntry
	for i := range entries {
		if entries[i].ID == "dialog-1" {
			found = &entries[i]
			break
		}
	}
	if found == nil {
		t.Fatal("dialog-1 not found after update")
	}
	if found.Status != "responded" {
		t.Errorf("expected status 'responded', got %q", found.Status)
	}
	if found.Accepted == nil || !*found.Accepted {
		t.Errorf("expected Accepted=true, got %v", found.Accepted)
	}
	if found.PromptText != "my answer" {
		t.Errorf("expected PromptText='my answer', got %q", found.PromptText)
	}

	// Non-existent ID
	updated2 := log.updateStatus("dialog-999", false, "", "responded")
	if updated2 {
		t.Error("updateStatus should return false for non-existent ID")
	}
}

func TestHandleDialogAuto_SetsBlockTimeout(t *testing.T) {
	params, _ := json.Marshal(map[string]any{"mode": "block", "timeout_ms": 60000})
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "dialog-auto", Params: params}
	session := &Session{}

	resp := handleDialogAuto(req, session, Config{})

	if session.DialogPolicy != "block" {
		t.Errorf("expected DialogPolicy=block, got %q", session.DialogPolicy)
	}
	if session.DialogBlockTimeoutMs != 60000 {
		t.Errorf("expected DialogBlockTimeoutMs=60000, got %d", session.DialogBlockTimeoutMs)
	}

	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success response, got success=%v error=%s", resp.Success, resp.Error)
	}
	var body map[string]any
	if err := json.Unmarshal(resp.Data, &body); err != nil {
		t.Fatalf("invalid response data: %v", err)
	}
	if body["mode"] != "block" {
		t.Errorf("expected response mode=block, got %v", body["mode"])
	}
	if body["timeout_ms"] != float64(60000) {
		t.Errorf("expected response timeout_ms=60000, got %v", body["timeout_ms"])
	}
}

func TestHandleDialogAuto_DefaultTimeout(t *testing.T) {
	params, _ := json.Marshal(map[string]any{"mode": "block"})
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "dialog-auto", Params: params}
	session := &Session{}

	resp := handleDialogAuto(req, session, Config{})

	if session.DialogPolicy != "block" {
		t.Errorf("expected DialogPolicy=block, got %q", session.DialogPolicy)
	}
	if session.DialogBlockTimeoutMs != 0 {
		t.Errorf("expected DialogBlockTimeoutMs=0 (unset), got %d", session.DialogBlockTimeoutMs)
	}

	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success response, got success=%v error=%s", resp.Success, resp.Error)
	}
	var body map[string]any
	if err := json.Unmarshal(resp.Data, &body); err != nil {
		t.Fatalf("invalid response data: %v", err)
	}
	if body["mode"] != "block" {
		t.Errorf("expected response mode=block, got %v", body["mode"])
	}
}

func TestHandleDialogAuto_InvalidMode(t *testing.T) {
	params, _ := json.Marshal(map[string]any{"mode": "bogus"})
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "dialog-auto", Params: params}
	session := &Session{}

	resp := handleDialogAuto(req, session, Config{})

	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected failure response, got success=%v error=%s", resp.Success, resp.Error)
	}
	if resp.Error == "" {
		t.Error("expected error message for invalid mode")
	}
}

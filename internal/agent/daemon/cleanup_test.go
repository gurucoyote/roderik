package daemon

import (
	"encoding/json"
	"testing"

	"roderik/internal/agent/protocol"
)

func TestDispatchCleanupNoBrowserIsVerified(t *testing.T) {
	line := []byte(`{"version":1,"id":"r1","action":"cleanup"}`)
	resp := dispatch(nil, line, NewSession(), Config{Desktop: true}, nil)
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success response, got %#v", resp)
	}
	var payload map[string]any
	if err := json.Unmarshal(resp.Data, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	verified, ok := payload["verified"].(bool)
	if !ok || !verified {
		t.Fatalf("expected verified=true, got %#v", payload["verified"])
	}
}

func TestHandleCleanupMissingSession(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "cleanup"}
	resp := handleCleanup(nil, req, nil, Config{})
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success response, got %#v", resp)
	}
	var payload map[string]any
	if err := json.Unmarshal(resp.Data, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload["no_session"] != true {
		t.Fatalf("expected no_session=true, got %#v", payload["no_session"])
	}
}

package daemon

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"roderik/internal/agent/protocol"
)

func TestHandleWaitRequiresCondition(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "wait"}
	resp := handleWait(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
}

func TestHandleWaitRefsValid(t *testing.T) {
	session := NewSession()
	go func() {
		time.Sleep(40 * time.Millisecond)
		session.mu.Lock()
		session.RefsValid = true
		session.mu.Unlock()
	}()
	params, _ := json.Marshal(map[string]any{"refs_valid": true})
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "wait", Params: params}
	resp := handleWait(context.Background(), req, session, Config{})
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success response, got %#v", resp)
	}
}

func TestHandleWaitRefsValidTimeout(t *testing.T) {
	session := NewSession()
	err := waitForRefsValidity(session, true, 30*time.Millisecond)
	if err == nil {
		t.Fatalf("expected timeout error")
	}
}

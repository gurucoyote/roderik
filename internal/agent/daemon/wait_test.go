package daemon

import (
	"context"
	"testing"

	"roderik/internal/agent/protocol"
)

func TestHandleWaitRequiresCondition(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "wait"}
	resp := handleWait(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
}

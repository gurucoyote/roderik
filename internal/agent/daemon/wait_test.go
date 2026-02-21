package daemon

import (
	"testing"

	"roderik/internal/agent/protocol"
)

func TestHandleWaitRequiresCondition(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "wait"}
	resp := handleWait(req, NewSession())
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
}

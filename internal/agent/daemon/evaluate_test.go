package daemon

import (
	"testing"

	"roderik/internal/agent/protocol"
)

func TestHandleEvaluateRequiresScript(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "evaluate"}
	resp := handleEvaluate(req, NewSession())
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
}

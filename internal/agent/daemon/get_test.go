package daemon

import (
	"testing"

	"roderik/internal/agent/protocol"
)

func TestHandleGetRequiresField(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "get"}
	resp := handleGet(req, NewSession())
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
}

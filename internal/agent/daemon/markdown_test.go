package daemon

import (
	"context"
	"testing"

	"roderik/internal/agent/protocol"
)

func TestHandleCaptureMarkdownRequiresSession(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "capture-markdown"}
	resp := handleCaptureMarkdown(context.Background(), req, nil, Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
}

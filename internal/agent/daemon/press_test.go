package daemon

import (
	"context"
	"testing"

	"roderik/internal/agent/protocol"
)

func TestHandlePressRequiresKey(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "press", Params: []byte(`{}`)}
	resp := handlePress(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
}

func TestResolveKey(t *testing.T) {
	if _, err := resolveKey("Enter"); err != nil {
		t.Fatalf("expected Enter to resolve: %v", err)
	}
	if _, err := resolveKey("x"); err != nil {
		t.Fatalf("expected single rune to resolve: %v", err)
	}
	if _, err := resolveKey("nope"); err == nil {
		t.Fatalf("expected unsupported key error")
	}
}

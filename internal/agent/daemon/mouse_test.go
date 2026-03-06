package daemon

import (
	"context"
	"strings"
	"testing"

	"roderik/internal/agent/protocol"
)

func TestHandleMouseMoveRequiresCoordinates(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "mouse-move", Params: []byte(`{}`)}
	resp := handleMouseMove(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
	if !strings.Contains(resp.Error, "x and y required") {
		t.Fatalf("unexpected error: %q", resp.Error)
	}
}

func TestHandleMouseClickRejectsInvalidButton(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "mouse-click", Params: []byte(`{"x":10,"y":20,"button":"nope"}`)}
	resp := handleMouseClick(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
	if !strings.Contains(resp.Error, "unsupported button") {
		t.Fatalf("unexpected error: %q", resp.Error)
	}
}

func TestResolveMouseButton(t *testing.T) {
	if got, err := resolveMouseButton(""); err != nil || got != "left" {
		t.Fatalf("expected default left, got %q err=%v", got, err)
	}
	if got, err := resolveMouseButton("middle"); err != nil || got != "middle" {
		t.Fatalf("expected middle, got %q err=%v", got, err)
	}
	if got, err := resolveMouseButton("right"); err != nil || got != "right" {
		t.Fatalf("expected right, got %q err=%v", got, err)
	}
	if _, err := resolveMouseButton("nope"); err == nil {
		t.Fatalf("expected unsupported button error")
	}
}

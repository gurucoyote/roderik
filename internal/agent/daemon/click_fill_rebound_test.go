package daemon

import (
	"context"
	"strings"
	"testing"

	"roderik/internal/agent/protocol"
)

// --- Input validation tests (RED: these handlers currently have no tests) ---

func TestHandleClickRequiresTarget(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "click", Params: []byte(`{}`)}
	resp := handleClick(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
	if !strings.Contains(resp.Error, "target") {
		t.Fatalf("expected target error, got: %q", resp.Error)
	}
}

func TestHandleClickNoPage(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "click", Params: []byte(`{"target":"@e1"}`)}
	resp := handleClick(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response when no page")
	}
}

func TestHandleFillRequiresTarget(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "fill", Params: []byte(`{}`)}
	resp := handleFill(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
	if !strings.Contains(resp.Error, "target") {
		t.Fatalf("expected target error, got: %q", resp.Error)
	}
}

func TestHandleFillNoPage(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "fill", Params: []byte(`{"target":"@e1","text":"hello"}`)}
	resp := handleFill(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response when no page")
	}
}

func TestHandleTypeRequiresTarget(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "type", Params: []byte(`{}`)}
	resp := handleType(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
	if !strings.Contains(resp.Error, "target") {
		t.Fatalf("expected target error, got: %q", resp.Error)
	}
}

func TestHandleTypeNoPage(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "type", Params: []byte(`{"target":"@e1","text":"hello"}`)}
	resp := handleType(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response when no page")
	}
}

// --- isDesktopTransientError comprehensive tests (RED: expand coverage) ---

func TestIsDesktopTransientErrorPatterns(t *testing.T) {
	tests := []struct {
		errMsg string
		want   bool
	}{
		// Core transient patterns (must match)
		{errMsg: "context deadline exceeded", want: true},
		{errMsg: "CONTEXT DEADLINE EXCEEDED", want: true},
		{errMsg: "  context deadline exceeded  ", want: true},
		{errMsg: "target closed", want: true},
		{errMsg: "websocket: close 1000", want: true},
		{errMsg: "websocket: close 1006 (abnormal)", want: true},
		{errMsg: "connection reset by peer", want: true},
		{errMsg: "use of closed network connection", want: true},
		{errMsg: "broken pipe", want: true},
		{errMsg: "EOF", want: true},
		{errMsg: "unexpected EOF", want: true},
		{errMsg: "no active page target available yet", want: true},

		// Non-transient patterns (must NOT match)
		{errMsg: "element not found", want: false},
		{errMsg: "target required", want: false},
		{errMsg: "no active page", want: false},
		{errMsg: "open: navigate: timeout", want: false},
		{errMsg: "click: element not visible", want: false},
		{errMsg: "", want: false},

		// Edge case: compound error wrapping
		{errMsg: "press: context deadline exceeded", want: true},
		{errMsg: "fill: target closed during operation", want: true},
		{errMsg: "click: websocket: close 1006", want: true},
		{errMsg: "type: broken pipe", want: true},
	}

	for _, tc := range tests {
		err := &testError{msg: tc.errMsg}
		got := isDesktopTransientError(err)
		if got != tc.want {
			t.Errorf("isDesktopTransientError(%q) = %v, want %v", tc.errMsg, got, tc.want)
		}
	}
}

func TestIsDesktopTransientErrorNil(t *testing.T) {
	if isDesktopTransientError(nil) {
		t.Fatal("expected false for nil error")
	}
}

// testError is a minimal error implementation for testing isDesktopTransientError.
type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}
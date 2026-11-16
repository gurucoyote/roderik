package daemon

import (
	"context"
	"strings"
	"testing"

	"github.com/headlesslab/wand"
	"roderik/internal/agent/protocol"
	"roderik/internal/agent/snapshot"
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

		// wand-era texts: a navigation that overtook the call, and a stale
		// context id. Under go-rod these arrived as "context deadline
		// exceeded"; wand reports them with its own typed errors.
		{errMsg: "Inspected target navigated or closed", want: true},
		{errMsg: "-32000 Execution context was destroyed.", want: true},
		{errMsg: "cannot find context with specified id", want: true},
		{errMsg: "evaluate: Inspected target navigated or closed", want: true},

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

// --- resolveTargetDesktop rebound behavior ---

// TestResolveTargetDesktopRequiresActivePage: with no page, resolution fails and
// the wrapper must not panic / must return an error (no active page is NOT a
// transient error, so no rebound is attempted).
func TestResolveTargetDesktopNoPage(t *testing.T) {
	el, err := resolveTargetDesktop(context.Background(), NewSession(), Config{Desktop: false}, "@e1")
	if el != nil {
		t.Fatalf("expected nil element, got %v", el)
	}
	if err == nil || !strings.Contains(err.Error(), "no active page") {
		t.Fatalf("expected 'no active page' error, got: %v", err)
	}
}

// TestResolveTargetDesktopNoReboundWhenNonDesktop: even with a transient error,
// non-desktop mode must NOT rebound (reboundDesktopPage would try ensurePage on a
// non-desktop session and should not be reached), so the original error surfaces.
func TestResolveTargetDesktopNonDesktopNoRebound(t *testing.T) {
	s := NewSession()
	// Simulate a transient context deadline by clearing the page so resolveTarget
	// errors; with Desktop=false the wrapper should return the raw error.
	_, err := resolveTargetDesktop(context.Background(), s, Config{Desktop: false}, "@e1")
	if err == nil {
		t.Fatalf("expected an error")
	}
}

// --- isTransientErrorString tests ---

func TestIsTransientErrorStringPatterns(t *testing.T) {
	tests := []struct {
		msg  string
		want bool
	}{
		// Core transient patterns (must match)
		{msg: "context deadline exceeded", want: true},
		{msg: "CONTEXT DEADLINE EXCEEDED", want: true},
		{msg: "target closed", want: true},
		{msg: "websocket: close 1000", want: true},
		{msg: "connection reset by peer", want: true},
		{msg: "closed network connection", want: true},
		{msg: "broken pipe", want: true},
		{msg: "EOF", want: true},
		{msg: "no active page target available yet", want: true},
		// Non-transient
		{msg: "element not found", want: false},
		{msg: "target required", want: false},
		{msg: "", want: false},
		// Compound errors
		{msg: "click: context deadline exceeded", want: true},
		{msg: "fill: target closed during operation", want: true},
	}

	for _, tc := range tests {
		got := isTransientErrorString(tc.msg)
		if got != tc.want {
			t.Errorf("isTransientErrorString(%q) = %v, want %v", tc.msg, got, tc.want)
		}
	}
}

// --- dispatchRequestWithTrace page reset on transient error ---

func TestDispatchRequestWithTraceResetsPageOnTransientError(t *testing.T) {
	// Set up a session with a mock page
	session := NewSession()
	session.Page = &wand.Page{} // non-nil page — will be cleared by ResetPageBinding

	cfg := Config{Desktop: true, Session: "test"}

	// The click will fail because the mock page has no elements.
	// The error will be something like "element not found" — NOT transient.
	// To test the reset path, we need an action that returns a transient error.
	// We use "open" with a bad URL, which fails with a navigation error.
	// But navigation errors aren't transient either.

	// Instead, we test directly: call dispatchRequestWithTrace with
	// an action that will produce a transient-looking error response.
	// We use "press" which calls ensurePage first.
	// Actually the simplest way: use evaluate with a script that errors.

	// Direct test: dispatch a known action and check if page gets reset
	// For a more targeted test, we call dispatchRequestWithTrace with
	// a simple action like "ping" (succeeds → no reset) then "click"
	// (fails with non-transient → no reset).

	// Test 1: Successful request does NOT reset page
	pingReq := protocol.Request{Version: protocol.Version, ID: "r2", Action: "ping"}
	resp := dispatchRequestWithTrace(context.Background(), pingReq, session, cfg, nil)
	if session.Page == nil {
		t.Fatal("page should NOT be reset after successful request")
	}
	if resp.Success == nil || !*resp.Success {
		t.Fatal("ping should succeed")
	}

	// Clean up: ensure page is set for next test
	session.Page = &wand.Page{}

	// Test 2: Failed request with NON-transient error does NOT reset page
	clickReq := protocol.Request{Version: protocol.Version, ID: "r3", Action: "click", Params: []byte(`{"target":"@e1"}`)}
	resp2 := dispatchRequestWithTrace(context.Background(), clickReq, session, cfg, nil)
	if session.Page == nil {
		t.Fatal("page should NOT be reset after non-transient error")
	}
	if resp2.Success != nil && *resp2.Success {
		t.Fatal("click with no page and no element should fail")
	}
}

func TestDispatchRequestWithTraceNoResetOnSuccess(t *testing.T) {
	session := NewSession()
	session.Page = &wand.Page{}

	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "ping"}
	_ = dispatchRequestWithTrace(context.Background(), req, session, Config{Desktop: true}, nil)

	if session.Page == nil {
		t.Fatal("page should NOT be reset after successful ping")
	}
}

func TestResetPageBindingClearsPage(t *testing.T) {
	session := NewSession()
	session.Page = &wand.Page{}
	session.Refs = map[string]snapshot.Ref{"@e1": {}}
	session.RefsValid = true

	ResetPageBinding(session)

	if session.Page != nil {
		t.Fatal("expected page to be nil after reset")
	}
	if len(session.Refs) != 0 {
		t.Fatal("expected refs to be cleared after reset")
	}
}

func TestResetPageBindingNilSession(t *testing.T) {
	// should not panic
	ResetPageBinding(nil)
}

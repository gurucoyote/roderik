package drivererr

import (
	"errors"
	"fmt"
	"testing"
)

// The marker lists were written against go-rod. wand reports the two
// navigation-in-flight cases with its own typed errors
// (cdp.ErrCtxDestroyed: "Inspected target navigated or closed" /
// "Execution context was destroyed."), and a stale context id with
// "Cannot find context with specified id". If those are not classified as
// transient, the rebound never fires and the session stays stuck on
// "no active page" - the failure mode this package exists to prevent.
func TestIsTransientMessage(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{"evaluate: context deadline exceeded", true},
		{"Runtime.evaluate: context deadline exceeded", true},
		{"target closed", true},
		{"websocket: close 1006 (abnormal closure)", true},
		{"read: connection reset by peer", true},
		{"use of closed network connection", true},
		{"write: broken pipe", true},
		{"unexpected EOF", true},
		{"Inspected target navigated or closed", true},
		{"Execution context was destroyed.", true},
		{"-32000 Cannot find context with specified id", true},

		{"", false},
		{"node not found", false},
		{"unknown ref @e9", false},
		{"SSRF check failed: blocked scheme: file", false},
		{"-32601 'Page.enable' wasn't found", false},
	}
	for _, c := range cases {
		if got := IsTransientMessage(c.msg); got != c.want {
			t.Errorf("IsTransientMessage(%q) = %v, want %v", c.msg, got, c.want)
		}
	}
}

func TestIsTransientWrappedError(t *testing.T) {
	wrapped := fmt.Errorf("click @e1: %w", errors.New("Inspected target navigated or closed"))
	if !IsTransient(wrapped) {
		t.Fatal("a wrapped navigation error must count as transient")
	}
	if IsTransient(nil) {
		t.Fatal("nil must not be transient")
	}
	if IsTransient(errors.New("node not found")) {
		t.Fatal("a protocol error must not be transient")
	}
}

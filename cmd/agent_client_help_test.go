package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestMaybeHandleAgentClientHelpList(t *testing.T) {
	buf := new(bytes.Buffer)
	agentClientCmd.SetOut(buf)
	defer agentClientCmd.SetOut(nil)

	handled, err := maybeHandleAgentClientHelp(agentClientCmd, []string{"help"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled=true")
	}
	out := buf.String()
	if !strings.Contains(out, "agent-client actions") {
		t.Fatalf("expected list header, got %q", out)
	}
	if !strings.Contains(out, "open: Navigate to URL") {
		t.Fatalf("expected open action in output, got %q", out)
	}
}

func TestMaybeHandleAgentClientHelpSingle(t *testing.T) {
	buf := new(bytes.Buffer)
	agentClientCmd.SetOut(buf)
	defer agentClientCmd.SetOut(nil)

	handled, err := maybeHandleAgentClientHelp(agentClientCmd, []string{"help", "wait"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !handled {
		t.Fatalf("expected handled=true")
	}
	out := buf.String()
	if !strings.Contains(out, "action: wait") {
		t.Fatalf("expected wait action details, got %q", out)
	}
	if !strings.Contains(out, "roderik agent-client wait --refs-valid") {
		t.Fatalf("expected wait example, got %q", out)
	}
}

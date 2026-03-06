package client

import (
	"runtime"
	"strings"
	"testing"
)

func TestDaemonStartupDiagnosticMissingEndpoint(t *testing.T) {
	t.Setenv("RODERIK_HOME", t.TempDir())
	msg := daemonStartupDiagnostic("missing")
	if runtime.GOOS == "windows" {
		if !strings.Contains(msg, "port file missing") {
			t.Fatalf("expected windows missing port diagnostic, got %q", msg)
		}
		return
	}
	if !strings.Contains(msg, "socket missing") {
		t.Fatalf("expected unix missing socket diagnostic, got %q", msg)
	}
}

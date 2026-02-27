package client

import "testing"

func TestBuildDaemonCommandDetached(t *testing.T) {
	cmd, err := buildDaemonCommand("roderik", "demo", false, Config{})
	if err != nil {
		t.Fatalf("build daemon command: %v", err)
	}
	if cmd.Cancel != nil {
		t.Fatalf("expected detached command without cancel")
	}
}

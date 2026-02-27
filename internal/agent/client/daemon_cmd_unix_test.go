//go:build !windows

package client

import "testing"

func TestBuildDaemonCommandSetsProcessGroup(t *testing.T) {
	cmd, err := buildDaemonCommand("roderik", "demo", false, Config{})
	if err != nil {
		t.Fatalf("build daemon command: %v", err)
	}
	if cmd.SysProcAttr == nil {
		t.Fatalf("expected syscall SysProcAttr")
	}
	if !cmd.SysProcAttr.Setpgid {
		t.Fatalf("expected Setpgid true")
	}
}

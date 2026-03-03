package cmd

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"roderik/internal/agent/protocol"
	"roderik/internal/buildinfo"
)

func TestFindWindowsRoderikExeUsesEnvOverride(t *testing.T) {
	tmp := t.TempDir()
	exe := filepath.Join(tmp, "roderik.exe")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatalf("write exe: %v", err)
	}
	t.Setenv("RODERIK_WINDOWS_EXE", exe)
	got, err := findWindowsRoderikExe()
	if err != nil {
		t.Fatalf("find exe: %v", err)
	}
	if got != exe {
		t.Fatalf("expected %s, got %s", exe, got)
	}
}

func TestFindWindowsRoderikExeEnvOverrideMissing(t *testing.T) {
	t.Setenv("RODERIK_WINDOWS_EXE", "/tmp/does-not-exist/roderik.exe")
	if _, err := findWindowsRoderikExe(); err == nil {
		t.Fatalf("expected error for missing override")
	}
}

func TestShouldDelegateDesktopToWindowsUsesWSLDetection(t *testing.T) {
	prev := wslRuntimeDetector
	t.Cleanup(func() {
		wslRuntimeDetector = prev
	})
	wslRuntimeDetector = func() bool { return true }
	t.Setenv("RODERIK_DESKTOP_NO_WINDOWS_DELEGATE", "")

	if !shouldDelegateDesktopToWindows() {
		t.Fatalf("expected delegation when WSL detector returns true")
	}
}

func TestShouldDelegateDesktopToWindowsHonorsOptOut(t *testing.T) {
	prev := wslRuntimeDetector
	t.Cleanup(func() {
		wslRuntimeDetector = prev
	})
	wslRuntimeDetector = func() bool { return true }
	t.Setenv("RODERIK_DESKTOP_NO_WINDOWS_DELEGATE", "1")

	if shouldDelegateDesktopToWindows() {
		t.Fatalf("expected opt-out env var to disable delegation")
	}
}

func TestPreflightDelegatedAgentClientFailsOnMismatch(t *testing.T) {
	script := writeFakeRoderikScript(t, `echo '{"success":true,"data":{"protocol_version":999,"build_version":"mismatch"}}'`)
	t.Setenv("RODERIK_WINDOWS_EXE", script)
	if err := preflightDelegatedAgentClient("default", "", "", ""); err == nil {
		t.Fatalf("expected preflight mismatch error")
	} else if !strings.Contains(err.Error(), "preflight mismatch") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPreflightDelegatedAgentClientSucceedsWhenCompatible(t *testing.T) {
	line := `{"success":true,"data":{"protocol_version":` +
		strconv.Itoa(protocol.Version) +
		`,"build_version":"` + buildinfo.Version() + `"}}`
	script := writeFakeRoderikScript(t, "echo '"+line+"'")
	t.Setenv("RODERIK_WINDOWS_EXE", script)
	if err := preflightDelegatedAgentClient("default", "", "", ""); err != nil {
		t.Fatalf("expected successful preflight: %v", err)
	}
}

func TestPreflightDelegatedAgentClientTimeout(t *testing.T) {
	script := writeFakeRoderikScript(t, "sleep 2\necho '{\"success\":true}'")
	t.Setenv("RODERIK_WINDOWS_EXE", script)
	t.Setenv("RODERIK_DELEGATED_PREFLIGHT_TIMEOUT_SEC", "1")
	err := preflightDelegatedAgentClient("default", "", "", "")
	if err == nil {
		t.Fatalf("expected preflight timeout")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got: %v", err)
	}
}

func writeFakeRoderikScript(t *testing.T, jsonLine string) string {
	t.Helper()
	tmp := t.TempDir()
	exe := filepath.Join(tmp, "roderik.exe")
	content := "#!/usr/bin/env bash\nset -euo pipefail\n" + jsonLine + "\n"
	if err := os.WriteFile(exe, []byte(content), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	return exe
}

package desktop

import (
	"strings"
	"testing"
)

func TestBuildWindowsChromeLaunchArgsAppModeIncludesStartURL(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_TABBED", "")
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/sync-app")
	t.Setenv("RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT", "")

	args := buildWindowsChromeLaunchArgs(`C:\Chrome\chrome.exe`, `C:\Users\Me\AppData\Local\Google\Chrome\User Data\Roderik`)
	got := strings.Join(args, " ")

	if !strings.Contains(got, "--app=https://example.com/sync-app") {
		t.Fatalf("expected app start URL in args, got: %s", got)
	}
	if !strings.Contains(got, "--remote-debugging-port=0") {
		t.Fatalf("expected dynamic debug port in args, got: %s", got)
	}
}

func TestBuildWindowsChromeLaunchArgsTabbedModeUsesExplicitURL(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_TABBED", "1")
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com/sync-tab")
	t.Setenv("RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT", "15555")

	args := buildWindowsChromeLaunchArgs(`C:\Chrome\chrome.exe`, `C:\Users\Me\AppData\Local\Google\Chrome\User Data\Roderik`)
	got := strings.Join(args, " ")

	if strings.Contains(got, "--app=") {
		t.Fatalf("did not expect app mode flag in tabbed args, got: %s", got)
	}
	if !strings.Contains(got, "https://example.com/sync-tab") {
		t.Fatalf("expected explicit tabbed start URL in args, got: %s", got)
	}
	if !strings.Contains(got, "--remote-debugging-port=15555") {
		t.Fatalf("expected override debug port in args, got: %s", got)
	}
}

func TestBuildWindowsChromeLaunchArgsDoesNotIncludeCmdWrapper(t *testing.T) {
	t.Setenv("RODERIK_DESKTOP_TABBED", "1")
	t.Setenv("RODERIK_DESKTOP_START_URL", "https://example.com")
	t.Setenv("RODERIK_DESKTOP_REMOTE_DEBUGGING_PORT", "0")

	args := buildWindowsChromeLaunchArgs(`C:\Program Files\Google\Chrome\Application\chrome.exe`, `C:\Users\Me\AppData\Local\Google\Chrome\User Data\Roderik`)
	got := strings.Join(args, " ")
	if strings.Contains(got, "/C start") {
		t.Fatalf("did not expect cmd.exe wrapper args, got: %s", got)
	}
	if !strings.Contains(got, "--remote-debugging-port=0") {
		t.Fatalf("expected remote debugging flag, got: %s", got)
	}
}

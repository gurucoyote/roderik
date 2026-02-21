package client

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseSnapshotInteractive(t *testing.T) {
	cmd, err := ParseCommand([]string{"snapshot", "-i"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "snapshot" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	expected := map[string]any{"interactive": true}
	if !reflect.DeepEqual(cmd.Params, expected) {
		t.Fatalf("unexpected params: %#v", cmd.Params)
	}
}

func TestParseOpen(t *testing.T) {
	cmd, err := ParseCommand([]string{"open", "https://example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "open" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	expected := map[string]any{"url": "https://example.com"}
	if !reflect.DeepEqual(cmd.Params, expected) {
		t.Fatalf("unexpected params: %#v", cmd.Params)
	}
}

func TestParsePing(t *testing.T) {
	cmd, err := ParseCommand([]string{"ping"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd.Action != "ping" {
		t.Fatalf("unexpected action: %q", cmd.Action)
	}
	if cmd.Params != nil {
		t.Fatalf("unexpected params: %#v", cmd.Params)
	}
}

func TestParseUnsupportedCommands(t *testing.T) {
	unsupported := []string{
		"check",
		"uncheck",
		"select",
		"scroll",
		"screenshot",
		"pdf",
		"state",
	}

	for _, name := range unsupported {
		if _, err := ParseCommand([]string{name}); err == nil || !strings.Contains(err.Error(), "unknown command") {
			t.Fatalf("expected unknown command error for %q, got %v", name, err)
		}
	}
}

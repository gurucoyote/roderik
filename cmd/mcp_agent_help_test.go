package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRunMCPAgentHelpToolListsCommands(t *testing.T) {
	out, err := runMCPAgentHelpTool(map[string]any{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var payload struct {
		Interface string `json:"interface"`
		Commands  []struct {
			Command string `json:"command"`
		} `json:"commands"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.Interface != "agent_help" {
		t.Fatalf("unexpected interface %q", payload.Interface)
	}
	if len(payload.Commands) == 0 {
		t.Fatalf("expected commands in payload")
	}
	foundDuck := false
	foundSnapshot := false
	foundSnapshotDiff := false
	foundCaptureMarkdown := false
	foundCaptureScreenshot := false
	foundCapturePDF := false
	foundToMarkdown := false
	for _, command := range payload.Commands {
		if command.Command == "duck" {
			foundDuck = true
		}
		if command.Command == "capture_markdown" {
			foundCaptureMarkdown = true
		}
		if command.Command == "snapshot" {
			foundSnapshot = true
		}
		if command.Command == "snapshot_diff" {
			foundSnapshotDiff = true
		}
		if command.Command == "capture_screenshot" {
			foundCaptureScreenshot = true
		}
		if command.Command == "capture_pdf" {
			foundCapturePDF = true
		}
		if command.Command == "to_markdown" {
			foundToMarkdown = true
		}
	}
	if !foundDuck {
		t.Fatalf("expected duck command in registry")
	}
	if !foundCaptureMarkdown {
		t.Fatalf("expected capture_markdown command in registry")
	}
	if !foundSnapshot {
		t.Fatalf("expected snapshot command in registry")
	}
	if !foundSnapshotDiff {
		t.Fatalf("expected snapshot_diff command in registry")
	}
	if !foundCaptureScreenshot {
		t.Fatalf("expected capture_screenshot command in registry")
	}
	if !foundCapturePDF {
		t.Fatalf("expected capture_pdf command in registry")
	}
	if foundToMarkdown {
		t.Fatalf("did not expect to_markdown command in command-bus registry")
	}
}

func TestRunMCPAgentHelpToolReturnsSingleCommand(t *testing.T) {
	out, err := runMCPAgentHelpTool(map[string]any{"command": "run_js"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, `"command": "run_js"`) {
		t.Fatalf("expected run_js command payload, got %q", out)
	}
	if strings.Contains(out, `"commands"`) {
		t.Fatalf("expected single command payload, got %q", out)
	}
}

func TestRunMCPAgentHelpToolRejectsUnknownCommand(t *testing.T) {
	_, err := runMCPAgentHelpTool(map[string]any{"command": "missing_cmd"})
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("expected unknown command error, got %v", err)
	}
}

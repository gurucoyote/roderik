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
	foundClick := false
	foundMouseMove := false
	foundMouseClick := false
	foundFill := false
	foundType := false
	foundPress := false
	foundWait := false
	foundPages := false
	foundUse := false
	foundSync := false
	foundBringToFront := false
	foundCloseTab := false
	foundCloseEmpty := false
	foundCleanup := false
	foundPing := false
	foundClose := false
	foundGet := false
	foundDuck := false
	foundSnapshot := false
	foundSnapshotDiff := false
	foundCaptureMarkdown := false
	foundCaptureScreenshot := false
	foundCapturePDF := false
	foundAnalyzeForm := false
	foundFillForm := false
	foundToMarkdown := false
	for _, command := range payload.Commands {
		if command.Command == "click" {
			foundClick = true
		}
		if command.Command == "mouse_move" {
			foundMouseMove = true
		}
		if command.Command == "mouse_click" {
			foundMouseClick = true
		}
		if command.Command == "fill" {
			foundFill = true
		}
		if command.Command == "type" {
			foundType = true
		}
		if command.Command == "press" {
			foundPress = true
		}
		if command.Command == "wait" {
			foundWait = true
		}
		if command.Command == "pages" {
			foundPages = true
		}
		if command.Command == "use" {
			foundUse = true
		}
		if command.Command == "sync" {
			foundSync = true
		}
		if command.Command == "bring_to_front" {
			foundBringToFront = true
		}
		if command.Command == "close_tab" {
			foundCloseTab = true
		}
		if command.Command == "close_empty" {
			foundCloseEmpty = true
		}
		if command.Command == "cleanup" {
			foundCleanup = true
		}
		if command.Command == "ping" {
			foundPing = true
		}
		if command.Command == "close" {
			foundClose = true
		}
		if command.Command == "get" {
			foundGet = true
		}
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
		if command.Command == "analyze_form" {
			foundAnalyzeForm = true
		}
		if command.Command == "fill_form" {
			foundFillForm = true
		}
	}
	if !foundClick {
		t.Fatalf("expected click command in registry")
	}
	if !foundMouseMove {
		t.Fatalf("expected mouse_move command in registry")
	}
	if !foundMouseClick {
		t.Fatalf("expected mouse_click command in registry")
	}
	if !foundFill {
		t.Fatalf("expected fill command in registry")
	}
	if !foundType {
		t.Fatalf("expected type command in registry")
	}
	if !foundPress {
		t.Fatalf("expected press command in registry")
	}
	if !foundWait {
		t.Fatalf("expected wait command in registry")
	}
	if !foundPages {
		t.Fatalf("expected pages command in registry")
	}
	if !foundUse {
		t.Fatalf("expected use command in registry")
	}
	if !foundSync {
		t.Fatalf("expected sync command in registry")
	}
	if !foundBringToFront {
		t.Fatalf("expected bring_to_front command in registry")
	}
	if !foundCloseTab {
		t.Fatalf("expected close_tab command in registry")
	}
	if !foundCloseEmpty {
		t.Fatalf("expected close_empty command in registry")
	}
	if !foundCleanup {
		t.Fatalf("expected cleanup command in registry")
	}
	if !foundPing {
		t.Fatalf("expected ping command in registry")
	}
	if !foundClose {
		t.Fatalf("expected close command in registry")
	}
	if !foundGet {
		t.Fatalf("expected get command in registry")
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
	if !foundAnalyzeForm {
		t.Fatalf("expected analyze_form command in registry")
	}
	if !foundFillForm {
		t.Fatalf("expected fill_form command in registry")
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

func TestRunMCPAgentHelpToolNormalizesHyphenToUnderscore(t *testing.T) {
	// agent_help should accept "analyze-form" same as "analyze_form"
	out, err := runMCPAgentHelpTool(map[string]any{"command": "analyze-form"})
	if err != nil {
		t.Fatalf("expected analyze-form alias to resolve, got error: %v", err)
	}
	if !strings.Contains(out, `"command": "analyze_form"`) {
		t.Fatalf("expected canonical analyze_form in payload, got %q", out)
	}

	out2, err2 := runMCPAgentHelpTool(map[string]any{"command": "fill-form"})
	if err2 != nil {
		t.Fatalf("expected fill-form alias to resolve, got error: %v", err2)
	}
	if !strings.Contains(out2, `"command": "fill_form"`) {
		t.Fatalf("expected canonical fill_form in payload, got %q", out2)
	}
}

func TestRunMCPAgentHelpToolUnderscoreCommandWorks(t *testing.T) {
	out, err := runMCPAgentHelpTool(map[string]any{"command": "analyze_form"})
	if err != nil {
		t.Fatalf("expected analyze_form to resolve, got error: %v", err)
	}
	if !strings.Contains(out, `"command": "analyze_form"`) {
		t.Fatalf("expected analyze_form in payload, got %q", out)
	}
}

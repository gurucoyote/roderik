package cmd

import (
	"errors"
	"strings"
	"testing"
)

func TestRunMCPYTTransToolUsesClientOnlyPath(t *testing.T) {
	prev := downloadTranscriptForAgentClient
	t.Cleanup(func() { downloadTranscriptForAgentClient = prev })
	downloadTranscriptForAgentClient = func(opts TranscriptOptions) (TranscriptResult, error) {
		if opts.URL != "https://youtu.be/abcdefghijk" {
			t.Fatalf("unexpected url %q", opts.URL)
		}
		return TranscriptResult{
			VideoID:  "abcdefghijk",
			Language: "en",
			TextPath: "/tmp/yt/video.txt",
			Text:     "Transcript body",
		}, nil
	}
	got, err := runMCPYTTransTool(map[string]any{"url": "https://youtu.be/abcdefghijk"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(got, "Transcript saved to /tmp/yt/video.txt") {
		t.Fatalf("unexpected output %q", got)
	}
}

func TestRunMCPYTTransToolPropagatesErrors(t *testing.T) {
	prev := downloadTranscriptForAgentClient
	t.Cleanup(func() { downloadTranscriptForAgentClient = prev })
	downloadTranscriptForAgentClient = func(opts TranscriptOptions) (TranscriptResult, error) {
		return TranscriptResult{}, errors.New("boom")
	}
	_, err := runMCPYTTransTool(map[string]any{"url": "https://youtu.be/abcdefghijk"})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected propagated error, got %v", err)
	}
}

func TestRunMCPYTTransToolRejectsSessionOverride(t *testing.T) {
	_, err := runMCPYTTransTool(map[string]any{
		"url":     "https://youtu.be/abcdefghijk",
		"session": "mcp-desktop",
	})
	if err == nil || !strings.Contains(err.Error(), "client-only") {
		t.Fatalf("expected session override rejection, got %v", err)
	}
}

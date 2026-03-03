package cmd

import (
	"errors"
	"strings"
	"testing"
)

func TestIsClientOnlyAction(t *testing.T) {
	if !isClientOnlyAction("duck") {
		t.Fatalf("expected duck to be client-only")
	}
	if !isClientOnlyAction("yttrans") {
		t.Fatalf("expected yttrans to be client-only")
	}
	if isClientOnlyAction("open") {
		t.Fatalf("expected open to not be client-only")
	}
}

func TestExecuteClientOnlyActionDuck(t *testing.T) {
	prev := searchDuckForAgentClient
	t.Cleanup(func() { searchDuckForAgentClient = prev })
	searchDuckForAgentClient = func(query string, num int) (string, error) {
		if query != "privacy search" {
			t.Fatalf("unexpected query %q", query)
		}
		if num != 7 {
			t.Fatalf("unexpected num %d", num)
		}
		return "duck result", nil
	}
	payload, err := executeClientOnlyAction("duck", map[string]any{
		"query": "privacy search",
		"num":   7,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, _ := payload["text"].(string); got != "duck result" {
		t.Fatalf("unexpected text %q", got)
	}
}

func TestExecuteClientOnlyActionDuckRequiresQuery(t *testing.T) {
	_, err := executeClientOnlyAction("duck", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "duck requires query") {
		t.Fatalf("expected query error, got %v", err)
	}
}

func TestExecuteClientOnlyActionDuckWrapsErrors(t *testing.T) {
	prev := searchDuckForAgentClient
	t.Cleanup(func() { searchDuckForAgentClient = prev })
	searchDuckForAgentClient = func(query string, num int) (string, error) {
		return "", errors.New("boom")
	}
	_, err := executeClientOnlyAction("duck", map[string]any{"query": "q"})
	if err == nil || !strings.Contains(err.Error(), "duck search failed") {
		t.Fatalf("expected wrapped error, got %v", err)
	}
}

func TestExecuteClientOnlyActionYTTrans(t *testing.T) {
	prev := downloadTranscriptForAgentClient
	t.Cleanup(func() { downloadTranscriptForAgentClient = prev })
	downloadTranscriptForAgentClient = func(opts TranscriptOptions) (TranscriptResult, error) {
		if opts.Language != "de" {
			t.Fatalf("unexpected language %q", opts.Language)
		}
		if opts.URL != "https://youtu.be/abcdefghijk" {
			t.Fatalf("unexpected url %q", opts.URL)
		}
		if opts.OutputFolder != "/tmp/yt" {
			t.Fatalf("unexpected output folder %q", opts.OutputFolder)
		}
		return TranscriptResult{
			VideoID:  "abcdefghijk",
			Language: "de",
			TextPath: "/tmp/yt/video.txt",
			Text:     "Hello world",
		}, nil
	}
	payload, err := executeClientOnlyAction("yttrans", map[string]any{
		"url":           "https://youtu.be/abcdefghijk",
		"language":      "de",
		"output_folder": "/tmp/yt",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := payload["video_id"]; got != "abcdefghijk" {
		t.Fatalf("unexpected video_id: %#v", got)
	}
	text, _ := payload["text"].(string)
	if !strings.Contains(text, "Transcript saved to /tmp/yt/video.txt") {
		t.Fatalf("unexpected text output: %q", text)
	}
}

func TestExecuteClientOnlyActionYTTransRequiresURL(t *testing.T) {
	_, err := executeClientOnlyAction("yttrans", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "yttrans requires url") {
		t.Fatalf("expected url error, got %v", err)
	}
}

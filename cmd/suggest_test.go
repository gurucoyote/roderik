package cmd

import (
	"strings"
	"testing"
)

func TestClosestSuggestions(t *testing.T) {
	got := closestSuggestions("snapshop", []string{"snapshot", "open", "wait"}, 3)
	if len(got) == 0 || got[0] != "snapshot" {
		t.Fatalf("expected snapshot suggestion, got %#v", got)
	}
}

func TestClosestSuggestionsNoMatch(t *testing.T) {
	got := closestSuggestions("zzzz", []string{"open", "wait"}, 3)
	if len(got) != 0 {
		t.Fatalf("expected no suggestions, got %#v", got)
	}
}

func TestFormatUnknownWithSuggestions(t *testing.T) {
	err := formatUnknownWithSuggestions("agent-client:", "snapshop", []string{"snapshot"})
	if err == nil || !strings.Contains(err.Error(), "did you mean") {
		t.Fatalf("expected suggestion text, got %v", err)
	}
}

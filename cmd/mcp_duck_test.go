package cmd

import (
	"errors"
	"strings"
	"testing"
)

func TestRunMCPDuckToolUsesClientOnlyPath(t *testing.T) {
	prev := searchDuckForAgentClient
	t.Cleanup(func() { searchDuckForAgentClient = prev })
	searchDuckForAgentClient = func(query string, num int) (string, error) {
		if query != "alpha beta" {
			t.Fatalf("unexpected query %q", query)
		}
		if num != 3 {
			t.Fatalf("unexpected num %d", num)
		}
		return "ok", nil
	}
	got, err := runMCPDuckTool(map[string]any{"query": "alpha beta", "num": 3})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "ok" {
		t.Fatalf("unexpected output %q", got)
	}
}

func TestRunMCPDuckToolPropagatesErrors(t *testing.T) {
	prev := searchDuckForAgentClient
	t.Cleanup(func() { searchDuckForAgentClient = prev })
	searchDuckForAgentClient = func(query string, num int) (string, error) {
		return "", errors.New("boom")
	}
	_, err := runMCPDuckTool(map[string]any{"query": "alpha beta"})
	if err == nil || !strings.Contains(err.Error(), "duck search failed") {
		t.Fatalf("expected wrapped duck error, got %v", err)
	}
}

func TestRunMCPDuckToolRejectsBackendOverride(t *testing.T) {
	_, err := runMCPDuckTool(map[string]any{
		"query":   "alpha beta",
		"backend": "desktop",
	})
	if err == nil || !strings.Contains(err.Error(), "client-only") {
		t.Fatalf("expected backend override rejection, got %v", err)
	}
}

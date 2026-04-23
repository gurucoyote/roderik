package intent

import (
	"strings"
	"testing"
)

func TestValidIntentsContainsAllExpected(t *testing.T) {
	expected := []string{
		"submit_form", "accept_cookies", "auth_action", "next_step",
		"pagination_next", "dismiss", "search_field", "generic",
	}
	for _, name := range expected {
		if !IsValidIntent(name) {
			t.Errorf("expected %q to be a valid intent", name)
		}
	}
}

func TestIsValidIntentRejectsUnknown(t *testing.T) {
	if IsValidIntent("no_such_intent") {
		t.Error("expected unknown intent to be rejected")
	}
	if IsValidIntent("") {
		t.Error("expected empty intent to be rejected")
	}
}

func TestIntentScoringJSContainsAllIntentScorers(t *testing.T) {
	js, err := IntentScoringJS("submit_form", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, v := range ValidIntents {
		if !strings.Contains(js, string(v)) {
			t.Errorf("JS missing intent scorer: %q", v)
		}
	}
}

func TestIntentScoringJSRejectsInvalidIntent(t *testing.T) {
	_, err := IntentScoringJS("no_such_intent", "")
	if err == nil {
		t.Error("expected error for invalid intent")
	}
	if !strings.Contains(err.Error(), "unknown intent") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestIntentScoringJSWithScope(t *testing.T) {
	js, err := IntentScoringJS("submit_form", "form.login")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(js, "form.login") {
		t.Error("expected JS to contain scope selector")
	}
}

func TestIntentScoringJSWithoutScope(t *testing.T) {
	js, err := IntentScoringJS("submit_form", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(js, "null") {
		t.Error("expected JS to contain null for empty scope")
	}
}

func TestIntentScoringJSReturnsIIFE(t *testing.T) {
	js, err := IntentScoringJS("generic", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(js, "(() => {") {
		t.Error("expected JS to start with IIFE")
	}
}

func TestIntentScoringJSIncludesGenericScorer(t *testing.T) {
	js, err := IntentScoringJS("generic", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(js, "generic") {
		t.Error("expected JS to contain generic scorer")
	}
	if !strings.Contains(js, "has background color") {
		t.Error("expected generic scorer to check background color")
	}
	if !strings.Contains(js, "large area") {
		t.Error("expected generic scorer to check area")
	}
}

func TestIntentScoringJSDismissMergesDialogLogic(t *testing.T) {
	js, err := IntentScoringJS("dismiss", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// dismiss scorer should include dialog/modal context
	if !strings.Contains(js, "dialog") || !strings.Contains(js, "modal") {
		t.Error("expected dismiss scorer to include dialog/modal context")
	}
	if !strings.Contains(js, "overlay/dialog/modal") {
		t.Error("expected dismiss reason to mention overlay/dialog/modal")
	}
}

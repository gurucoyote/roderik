package daemon

import (
	"context"
	"strings"
	"testing"

	"roderik/internal/agent/protocol"
)

func TestHandlePressRequiresKey(t *testing.T) {
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "press", Params: []byte(`{}`)}
	resp := handlePress(context.Background(), req, NewSession(), Config{})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error response")
	}
}

func TestResolveKey(t *testing.T) {
	if _, err := resolveKey("Enter"); err != nil {
		t.Fatalf("expected Enter to resolve: %v", err)
	}
	if _, err := resolveKey("x"); err != nil {
		t.Fatalf("expected single rune to resolve: %v", err)
	}
	if _, err := resolveKey("nope"); err == nil {
		t.Fatalf("expected unsupported key error")
	}
}

// --- Modifier key combo parsing tests (Bug 4) ---

func TestParseKeyComboSingleKey(t *testing.T) {
	mods, key, err := parseKeyCombo("Enter")
	if err != nil {
		t.Fatalf("expected Enter to parse: %v", err)
	}
	if len(mods) != 0 {
		t.Fatalf("expected no modifiers, got %v", mods)
	}
	if key != "Enter" {
		t.Fatalf("expected key=Enter, got %q", key)
	}
}

func TestParseKeyComboSingleRune(t *testing.T) {
	mods, key, err := parseKeyCombo("x")
	if err != nil {
		t.Fatalf("expected 'x' to parse: %v", err)
	}
	if len(mods) != 0 {
		t.Fatalf("expected no modifiers, got %v", mods)
	}
	if key != "x" {
		t.Fatalf("expected key=x, got %q", key)
	}
}

func TestParseKeyComboControlPlusKey(t *testing.T) {
	tests := []struct {
		combo    string
		wantMods []string
		wantKey  string
	}{
		{"Control+a", []string{"Control"}, "a"},
		{"Ctrl+a", []string{"Control"}, "a"},
		{"ctrl+a", []string{"Control"}, "a"},
		{"CONTROL+A", []string{"Control"}, "A"}, // preserves original key case
	}
	for _, tc := range tests {
		mods, key, err := parseKeyCombo(tc.combo)
		if err != nil {
			t.Fatalf("expected %q to parse: %v", tc.combo, err)
		}
		if len(mods) != 1 || mods[0] != tc.wantMods[0] {
			t.Fatalf("expected %v, got %v for %q", tc.wantMods, mods, tc.combo)
		}
		if key != tc.wantKey {
			t.Fatalf("expected key=%q, got %q for %q", tc.wantKey, key, tc.combo)
		}
	}
}

func TestParseKeyComboShiftPlusTab(t *testing.T) {
	mods, key, err := parseKeyCombo("Shift+Tab")
	if err != nil {
		t.Fatalf("expected Shift+Tab to parse: %v", err)
	}
	if len(mods) != 1 || mods[0] != "Shift" {
		t.Fatalf("expected [Shift], got %v", mods)
	}
	if key != "Tab" {
		t.Fatalf("expected key=Tab, got %q", key)
	}
}

func TestParseKeyComboAltPlusF4(t *testing.T) {
	mods, key, err := parseKeyCombo("Alt+F4")
	if err != nil {
		t.Fatalf("expected Alt+F4 to parse: %v", err)
	}
	if len(mods) != 1 || mods[0] != "Alt" {
		t.Fatalf("expected [Alt], got %v", mods)
	}
	if key != "F4" {
		t.Fatalf("expected key=F4, got %q", key)
	}
}

func TestParseKeyComboMetaPlusKey(t *testing.T) {
	tests := []string{"Meta+v", "meta+v", "Command+v", "cmd+v", "Super+v"}
	for _, combo := range tests {
		mods, key, err := parseKeyCombo(combo)
		if err != nil {
			t.Fatalf("expected %q to parse: %v", combo, err)
		}
		if len(mods) != 1 || (mods[0] != "Meta" && mods[0] != "Command") {
			t.Fatalf("expected [Meta] for %q, got %v", combo, mods)
		}
		if key != "v" {
			t.Fatalf("expected key=v, got %q for %q", key, combo)
		}
	}
}

func TestParseKeyComboMultipleModifiers(t *testing.T) {
	mods, key, err := parseKeyCombo("Control+Shift+t")
	if err != nil {
		t.Fatalf("expected Control+Shift+t to parse: %v", err)
	}
	if len(mods) != 2 {
		t.Fatalf("expected 2 modifiers, got %d: %v", len(mods), mods)
	}
	if key != "t" {
		t.Fatalf("expected key=t, got %q", key)
	}
}

func TestParseKeyComboNoModifier(t *testing.T) {
	// Keys with + in the name like "End" or "PageUp" should not be parsed as combos
	mods, key, err := parseKeyCombo("End")
	if err != nil {
		t.Fatalf("expected End to parse: %v", err)
	}
	if len(mods) != 0 {
		t.Fatalf("End should NOT be parsed as modifier+key combo, got %v", mods)
	}
	if key != "End" {
		t.Fatalf("expected key=End, got %q", key)
	}
}

func TestParseKeyComboEmpty(t *testing.T) {
	_, _, err := parseKeyCombo("")
	if err == nil {
		t.Fatal("expected error for empty string")
	}
}

func TestParseKeyComboWhitespace(t *testing.T) {
	mods, key, err := parseKeyCombo(" Control + a ")
	if err != nil {
		t.Fatalf("expected whitespace combo to parse: %v", err)
	}
	if len(mods) != 1 || mods[0] != "Control" {
		t.Fatalf("expected [Control], got %v", mods)
	}
	if key != "a" {
		t.Fatalf("expected key=a, got %q", key)
	}
}

func TestParseKeyComboInvalidModifier(t *testing.T) {
	_, _, err := parseKeyCombo("Hyper+z")
	if err == nil {
		t.Fatal("expected error for invalid modifier Hyper")
	}
	if !strings.Contains(err.Error(), "unknown modifier") {
		t.Fatalf("expected 'unknown modifier' error, got: %v", err)
	}
}

func TestResolveModifierKey(t *testing.T) {
	// Test valid modifiers
	mustResolve := []string{"Control", "Ctrl", "Shift", "Alt", "Meta", "Command"}
	for _, m := range mustResolve {
		if _, err := resolveModifierKey(m); err != nil {
			t.Errorf("expected %q to resolve: %v", m, err)
		}
	}

	// Test invalid modifier
	if _, err := resolveModifierKey("Hyper"); err == nil {
		t.Fatal("expected error for Hyper")
	}
}

func TestHandlePressControlPlusA(t *testing.T) {
	// Test that the press command accepts "Control+a" without error at the resolve phase.
	// The actual keyboard simulation requires a real browser, so we test the parsing path.
	_, _, err := parseKeyCombo("Control+a")
	if err != nil {
		t.Fatalf("expected Control+a to parse without error: %v", err)
	}
}

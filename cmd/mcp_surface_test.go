package cmd

import "testing"

func TestMCPLegacyToolsEnabledDefaultsFalse(t *testing.T) {
	t.Setenv("RODERIK_MCP_ENABLE_LEGACY_TOOLS", "")
	if mcpLegacyToolsEnabled() {
		t.Fatalf("expected legacy tools disabled by default")
	}
}

func TestMCPLegacyToolsEnabledParsesTruthyValues(t *testing.T) {
	for _, value := range []string{"1", "true", "yes", "on"} {
		t.Setenv("RODERIK_MCP_ENABLE_LEGACY_TOOLS", value)
		if !mcpLegacyToolsEnabled() {
			t.Fatalf("expected %q to enable legacy tools", value)
		}
	}
}

func TestMCPLegacyToolsEnabledParsesFalsyValues(t *testing.T) {
	for _, value := range []string{"0", "false", "no", "off", "bogus"} {
		t.Setenv("RODERIK_MCP_ENABLE_LEGACY_TOOLS", value)
		if mcpLegacyToolsEnabled() {
			t.Fatalf("expected %q to disable legacy tools", value)
		}
	}
}

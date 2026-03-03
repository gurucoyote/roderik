package cmd

import (
	"context"
	"encoding/json"
	"testing"

	"roderik/internal/agent/client"
	"roderik/internal/agent/protocol"
)

func TestRunMCPNetworkListToolUsesDesktopBackendOverride(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool { return false }

	calls := 0
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		calls++
		ok := true
		if req.Action == "ping" {
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok}, nil
		}
		if req.Action != "network-list" {
			t.Fatalf("unexpected action %q", req.Action)
		}
		if !cfg.Desktop || cfg.Session != mcpDesktopSession {
			t.Fatalf("expected desktop config, got %#v", cfg)
		}
		data, _ := json.Marshal(map[string]any{"entries": []any{}})
		return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
	}

	_, err := runMCPNetworkListTool(context.Background(), rt, map[string]any{"backend": "desktop"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls < 2 {
		t.Fatalf("expected ping + action calls, got %d", calls)
	}
}

func TestResolveBackendFromArgsRejectsSessionOverride(t *testing.T) {
	_, err := resolveBackendFromArgs(map[string]any{"session": "mcp-desktop"}, mcpBackendHeadless)
	if err == nil {
		t.Fatalf("expected session override error")
	}
}

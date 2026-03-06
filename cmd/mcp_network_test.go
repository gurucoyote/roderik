package cmd

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
)

func TestRunMCPNetworkListToolDispatchesInProcess(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeHeadless)
	rt.actions = map[string]struct{}{"network-list": {}}
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		if req.Action != "network-list" {
			t.Fatalf("unexpected action %q", req.Action)
		}
		ok := true
		data, _ := json.Marshal(map[string]any{"entries": []any{}})
		return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
	}

	_, err := runMCPNetworkListTool(context.Background(), rt, map[string]any{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunMCPNetworkListToolRejectsBackendOverride(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeHeadless)
	rt.actions = map[string]struct{}{"network-list": {}}
	_, err := runMCPNetworkListTool(context.Background(), rt, map[string]any{"backend": "desktop"})
	if err == nil || !strings.Contains(err.Error(), "backend override") {
		t.Fatalf("expected backend override rejection, got %v", err)
	}
}

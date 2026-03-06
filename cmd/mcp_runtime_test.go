package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"roderik/internal/agent/client"
	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
)

func TestNewMCPDaemonRuntimeSetsModeConfig(t *testing.T) {
	headless := newMCPDaemonRuntime(mcpRuntimeHeadless)
	if headless.cfg.Desktop {
		t.Fatalf("expected headless runtime")
	}
	if headless.cfg.Session != "mcp-headless" {
		t.Fatalf("unexpected headless session %q", headless.cfg.Session)
	}

	desktop := newMCPDaemonRuntime(mcpRuntimeDesktop)
	if !desktop.cfg.Desktop {
		t.Fatalf("expected desktop runtime")
	}
	if desktop.cfg.Session != "mcp-desktop" {
		t.Fatalf("unexpected desktop session %q", desktop.cfg.Session)
	}
	if desktop.cfg.Profile == "" {
		t.Fatalf("expected desktop profile to be set")
	}
	if strings.TrimSpace(desktop.clientCfg.LogFile) == "" {
		t.Fatalf("expected desktop daemon log file path to be configured")
	}
	if !strings.Contains(desktop.clientCfg.LogFile, "agent-daemon-mcp-desktop.log") {
		t.Fatalf("unexpected desktop daemon log path %q", desktop.clientCfg.LogFile)
	}
}

func TestMCPDaemonRuntimeRunActionDispatchesRequest(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeHeadless)
	rt.actions = map[string]struct{}{"open": {}}
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		if req.Action != "open" {
			t.Fatalf("unexpected action %q", req.Action)
		}
		var params map[string]any
		_ = json.Unmarshal(req.Params, &params)
		if params["url"] != "https://example.com" {
			t.Fatalf("unexpected params %#v", params)
		}
		ok := true
		data, _ := json.Marshal(map[string]any{"url": "https://example.com"})
		return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
	}

	payload, err := rt.runAction(context.Background(), "open", map[string]any{"url": "https://example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if payload["url"] != "https://example.com" {
		t.Fatalf("unexpected payload %#v", payload)
	}
}

func TestMCPDaemonRuntimeRunActionUsesClientSenderByDefault(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeHeadless)
	rt.actions = map[string]struct{}{"open": {}}
	rt.dispatch = nil
	called := false
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		called = true
		if cfg.Session != "mcp-headless" {
			t.Fatalf("unexpected session %q", cfg.Session)
		}
		if req.Action != "open" {
			t.Fatalf("unexpected action %q", req.Action)
		}
		var params map[string]any
		_ = json.Unmarshal(req.Params, &params)
		if params["url"] != "https://example.com" {
			t.Fatalf("unexpected params %#v", params)
		}
		ok := true
		data, _ := json.Marshal(map[string]any{"url": "https://example.com"})
		return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
	}

	payload, err := rt.runAction(context.Background(), "open", map[string]any{"url": "https://example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatalf("expected sender to be called")
	}
	if payload["url"] != "https://example.com" {
		t.Fatalf("unexpected payload %#v", payload)
	}
}

func TestMCPDaemonRuntimeRunActionRejectsRoutingOverride(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeHeadless)
	rt.actions = map[string]struct{}{"open": {}}
	_, err := rt.runAction(context.Background(), "open", map[string]any{"backend": "desktop"})
	if err == nil || !strings.Contains(err.Error(), "backend override") {
		t.Fatalf("expected backend override error, got %v", err)
	}
}

func TestMCPDaemonRuntimeShutdownCallsCleanupThenClose(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeHeadless)
	rt.actions = map[string]struct{}{"cleanup": {}, "close": {}}
	calls := []string{}
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		calls = append(calls, req.Action)
		ok := true
		return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok}
	}

	if err := rt.shutdown(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(calls) != 2 || calls[0] != "cleanup" || calls[1] != "close" {
		t.Fatalf("unexpected calls %#v", calls)
	}
}

func TestMCPDaemonRuntimeDesktopRetriesTransientError(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeDesktop)
	rt.actions = map[string]struct{}{"evaluate": {}}
	attempts := 0
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		attempts++
		if attempts == 1 {
			ok := false
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Error: "evaluate: context deadline exceeded"}
		}
		ok := true
		data, _ := json.Marshal(map[string]any{"result": "ok"})
		return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
	}

	payload, err := rt.runAction(context.Background(), "evaluate", map[string]any{"script": "1+1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 attempts, got %d", attempts)
	}
	if payload["result"] != "ok" {
		t.Fatalf("unexpected payload %#v", payload)
	}
}

func TestMCPDaemonRuntimeDesktopRetriesEmptySnapshot(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeDesktop)
	rt.actions = map[string]struct{}{"snapshot": {}}
	attempts := 0
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		attempts++
		ok := true
		if attempts == 1 {
			data, _ := json.Marshal(map[string]any{"text": "", "refs": map[string]any{}})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
		}
		data, _ := json.Marshal(map[string]any{"text": "@e1 heading \"ok\"", "refs": map[string]any{"e1": map[string]any{"selector": "h1"}}})
		return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
	}

	payload, err := rt.runAction(context.Background(), "snapshot", map[string]any{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 attempts, got %d", attempts)
	}
	if !strings.Contains(stringArgFromAny(payload["text"]), "heading") {
		t.Fatalf("unexpected payload %#v", payload)
	}
}

func TestMCPDaemonRuntimeDesktopPreflightPingBeforeRead(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeDesktop)
	rt.dispatch = nil
	rt.actions = map[string]struct{}{"evaluate": {}}
	calls := []string{}
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		calls = append(calls, req.Action)
		ok := true
		switch req.Action {
		case "ping":
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok}, nil
		case "evaluate":
			data, _ := json.Marshal(map[string]any{"result": "ok"})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
		default:
			t.Fatalf("unexpected action %q", req.Action)
			return protocol.Response{}, nil
		}
	}

	payload, err := rt.runAction(context.Background(), "evaluate", map[string]any{"script": "() => 1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(calls) < 2 || calls[0] != "ping" {
		t.Fatalf("expected first call to be preflight ping, got calls=%#v", calls)
	}
	if calls[len(calls)-1] != "evaluate" {
		t.Fatalf("expected evaluate after ping preflight, got calls=%#v", calls)
	}
	if payload["result"] != "ok" {
		t.Fatalf("unexpected payload %#v", payload)
	}
}

func TestMCPDaemonRuntimeDesktopPreflightPingFailure(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeDesktop)
	rt.dispatch = nil
	rt.actions = map[string]struct{}{"evaluate": {}}
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		if req.Action == "ping" {
			return protocol.Response{}, errors.New("preflight unavailable")
		}
		t.Fatalf("evaluate should not run when preflight ping fails")
		return protocol.Response{}, nil
	}

	_, err := rt.runAction(context.Background(), "evaluate", map[string]any{"script": "() => 1"})
	if err == nil || !strings.Contains(err.Error(), "preflight ping failed") {
		t.Fatalf("expected preflight ping failure, got %v", err)
	}
}

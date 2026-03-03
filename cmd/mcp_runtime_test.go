package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"roderik/internal/agent/client"
	"roderik/internal/agent/protocol"
)

func testPingResponse(t *testing.T, id string, actions ...string) protocol.Response {
	t.Helper()
	ok := true
	data, err := json.Marshal(map[string]any{
		"capabilities": map[string]any{
			"actions": actions,
		},
	})
	if err != nil {
		t.Fatalf("marshal ping response: %v", err)
	}
	return protocol.Response{
		Version: protocol.Version,
		ID:      id,
		Success: &ok,
		Data:    data,
	}
}

func TestMCPDaemonRuntimeEnsureBackendMarksOpened(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool {
		return false
	}
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		return testPingResponse(t, req.ID, "ping"), nil
	}

	if err := rt.ensureBackendSession(context.Background(), mcpBackendHeadless); err != nil {
		t.Fatalf("ensureBackendSession failed: %v", err)
	}

	rt.mu.Lock()
	entry := rt.sessions[mcpBackendHeadless]
	rt.mu.Unlock()
	if !entry.opened {
		t.Fatalf("expected headless session to be marked opened")
	}
}

func TestMCPDaemonRuntimeEnsureBackendDoesNotMarkPreexisting(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool {
		return true
	}
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		return testPingResponse(t, req.ID, "ping"), nil
	}

	if err := rt.ensureBackendSession(context.Background(), mcpBackendDesktop); err != nil {
		t.Fatalf("ensureBackendSession failed: %v", err)
	}

	rt.mu.Lock()
	entry := rt.sessions[mcpBackendDesktop]
	rt.mu.Unlock()
	if entry.opened {
		t.Fatalf("expected desktop session to remain unopened when already reachable")
	}
}

func TestMCPDaemonRuntimeShutdownOpenedSessionsOnly(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.sessions[mcpBackendHeadless] = mcpManagedSession{
		config: client.Config{Session: "mcp-headless"},
		opened: true,
	}
	rt.sessions[mcpBackendDesktop] = mcpManagedSession{
		config: client.Config{Session: "mcp-desktop", Desktop: true},
		opened: false,
	}

	var closed []string
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		if req.Action != "close" {
			t.Fatalf("unexpected action %q", req.Action)
		}
		closed = append(closed, cfg.Session)
		ok := true
		return protocol.Response{
			Version: protocol.Version,
			ID:      req.ID,
			Success: &ok,
		}, nil
	}

	if err := rt.shutdownOpenedSessions(context.Background()); err != nil {
		t.Fatalf("shutdownOpenedSessions failed: %v", err)
	}
	if len(closed) != 1 || closed[0] != "mcp-headless" {
		t.Fatalf("expected only mcp-headless to be closed, got %#v", closed)
	}
}

func TestMCPDaemonRuntimeShutdownAggregatesErrors(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.sessions[mcpBackendHeadless] = mcpManagedSession{
		config: client.Config{Session: "mcp-headless"},
		opened: true,
	}
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		return protocol.Response{}, errors.New("boom")
	}

	err := rt.shutdownOpenedSessions(context.Background())
	if err == nil {
		t.Fatalf("expected shutdown error")
	}
}

func TestMCPDaemonRuntimeEnsureBackendFailsOnMissingCapabilities(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool { return false }
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		ok := true
		return protocol.Response{
			Version: protocol.Version,
			ID:      req.ID,
			Success: &ok,
		}, nil
	}

	err := rt.ensureBackendSession(context.Background(), mcpBackendHeadless)
	if err == nil {
		t.Fatalf("expected handshake failure")
	}
	if got := err.Error(); !strings.Contains(got, "handshake failed") || !strings.Contains(got, "stale daemon binary") {
		t.Fatalf("unexpected error %q", got)
	}
}

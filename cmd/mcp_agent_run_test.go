package cmd

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
)

func newTestMCPRuntime(actions ...string) *mcpDaemonRuntime {
	rt := newMCPDaemonRuntime(mcpRuntimeHeadless)
	rt.actions = map[string]struct{}{}
	for _, action := range actions {
		rt.actions[action] = struct{}{}
	}
	return rt
}

func TestRunMCPAgentRunToolDispatchesClientOnlyDuck(t *testing.T) {
	prev := searchDuckForAgentClient
	t.Cleanup(func() { searchDuckForAgentClient = prev })
	searchDuckForAgentClient = func(query string, num int) (string, error) {
		if query != "agentic browsing" {
			t.Fatalf("unexpected query %q", query)
		}
		if num != 4 {
			t.Fatalf("unexpected num %d", num)
		}
		return "duck ok", nil
	}

	out, err := runMCPAgentRunTool(context.Background(), nil, map[string]any{
		"command": "duck",
		"args": map[string]any{
			"query": "agentic browsing",
			"num":   4,
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out == nil || len(out.Content) == 0 {
		t.Fatalf("expected tool output")
	}
}

func TestRunMCPAgentRunToolDispatchesDaemonCommand(t *testing.T) {
	rt := newTestMCPRuntime("open")
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		ok := true
		if req.Action != "open" {
			t.Fatalf("unexpected action %q", req.Action)
		}
		var params map[string]any
		_ = json.Unmarshal(req.Params, &params)
		if params["url"] != "https://example.com" {
			t.Fatalf("unexpected params %#v", params)
		}
		data, _ := json.Marshal(map[string]any{"url": "https://example.com"})
		return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
	}

	out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "load_url",
		"args": map[string]any{
			"url": "https://example.com",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out == nil || len(out.Content) == 0 {
		t.Fatalf("expected tool output")
	}
}

func TestRunMCPAgentRunToolRejectsBackendOverride(t *testing.T) {
	rt := newTestMCPRuntime("open")
	_, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "load_url",
		"backend": "desktop",
		"args":    map[string]any{"url": "https://example.com"},
	})
	if err == nil || !strings.Contains(err.Error(), "backend override") {
		t.Fatalf("expected backend override rejection, got %v", err)
	}
}

func TestRunMCPAgentRunToolDispatchesSnapshotDiff(t *testing.T) {
	rt := newTestMCPRuntime("snapshot")
	snapCalls := 0
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		ok := true
		if req.Action != "snapshot" {
			t.Fatalf("unexpected action %q", req.Action)
		}
		snapCalls++
		if snapCalls == 1 {
			data, _ := json.Marshal(map[string]any{
				"text":            "@e1 heading \"Hello\"",
				"refs":            map[string]any{"@e1": map[string]any{"role": "heading", "name": "Hello"}},
				"refs_valid":      true,
				"refs_generation": float64(1),
			})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
		}
		data, _ := json.Marshal(map[string]any{
			"text":            "@e1 heading \"Hello\"\n@e2 link \"Docs\"",
			"refs":            map[string]any{"@e1": map[string]any{"role": "heading", "name": "Hello"}, "@e2": map[string]any{"role": "link", "name": "Docs"}},
			"refs_valid":      true,
			"refs_generation": float64(2),
		})
		return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
	}

	first, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{"command": "snapshot_diff"})
	if err != nil {
		t.Fatalf("unexpected first call error: %v", err)
	}
	firstText := mustMCPTextResult(t, first)
	if !strings.Contains(firstText, `"has_previous": false`) {
		t.Fatalf("expected baseline response, got %s", firstText)
	}

	second, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{"command": "snapshot_diff"})
	if err != nil {
		t.Fatalf("unexpected second call error: %v", err)
	}
	secondText := mustMCPTextResult(t, second)
	if !strings.Contains(secondText, `"has_previous": true`) {
		t.Fatalf("expected has_previous true, got %s", secondText)
	}
}

func TestRunMCPAgentRunToolDispatchesCaptureScreenshot(t *testing.T) {
	rt := newTestMCPRuntime("capture-screenshot")
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		ok := true
		if req.Action != "capture-screenshot" {
			t.Fatalf("unexpected action %q", req.Action)
		}
		data, _ := json.Marshal(map[string]any{
			"mode":           "binary",
			"content_type":   "image/png",
			"content_base64": "AQID",
			"text":           "shot",
		})
		return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
	}

	out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{"command": "capture_screenshot"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out == nil || len(out.Content) == 0 {
		t.Fatalf("expected tool output")
	}
}

func TestRunMCPAgentRunToolDispatchesCapturePDF(t *testing.T) {
	rt := newTestMCPRuntime("capture-pdf")
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		ok := true
		if req.Action != "capture-pdf" {
			t.Fatalf("unexpected action %q", req.Action)
		}
		data, _ := json.Marshal(map[string]any{
			"mode":           "binary",
			"content_type":   "application/pdf",
			"content_base64": "JVBERg==",
			"text":           "pdf",
		})
		return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
	}

	out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{"command": "capture_pdf"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out == nil || len(out.Content) == 0 {
		t.Fatalf("expected tool output")
	}
}

func TestRunMCPAgentRunToolRejectsUnknownCommand(t *testing.T) {
	_, err := runMCPAgentRunTool(context.Background(), nil, map[string]any{"command": "missing"})
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("expected unknown command error, got %v", err)
	}
}

func TestRunMCPAgentRunToolSuggestsClosestCommand(t *testing.T) {
	_, err := runMCPAgentRunTool(context.Background(), nil, map[string]any{"command": "captur_markdown"})
	if err == nil || !strings.Contains(err.Error(), `did you mean "capture_markdown"`) {
		t.Fatalf("expected suggestion in error, got %v", err)
	}
}

func TestRunMCPAgentRunToolRejectsInvalidArgsType(t *testing.T) {
	_, err := runMCPAgentRunTool(context.Background(), nil, map[string]any{
		"command": "duck",
		"args":    123,
	})
	if err == nil || !strings.Contains(err.Error(), "args must be an object") {
		t.Fatalf("expected args type error, got %v", err)
	}
}

func mustMCPTextResult(t *testing.T, out *mcp.CallToolResult) string {
	t.Helper()
	if out == nil || len(out.Content) == 0 {
		t.Fatalf("expected tool output")
	}
	text, ok := out.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected text content, got %#v", out.Content[0])
	}
	return text.Text
}

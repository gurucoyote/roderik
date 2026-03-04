package cmd

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"roderik/internal/agent/client"
	"roderik/internal/agent/protocol"
)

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
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool { return false }
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		ok := true
		switch req.Action {
		case "ping":
			return testPingResponse(t, req.ID, "open"), nil
		case "open":
			if !cfg.Desktop {
				t.Fatalf("expected desktop cfg for backend override")
			}
			var params map[string]any
			_ = json.Unmarshal(req.Params, &params)
			if params["url"] != "https://example.com" {
				t.Fatalf("unexpected params %#v", params)
			}
			data, _ := json.Marshal(map[string]any{"url": "https://example.com"})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
		default:
			t.Fatalf("unexpected action %q", req.Action)
		}
		return protocol.Response{}, nil
	}

	out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "load_url",
		"backend": "desktop",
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

func TestRunMCPAgentRunToolDispatchesCaptureMarkdown(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool { return false }
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		ok := true
		switch req.Action {
		case "ping":
			return testPingResponse(t, req.ID, "capture-markdown"), nil
		case "capture-markdown":
			data, _ := json.Marshal(map[string]any{"markdown": "# Title"})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
		default:
			t.Fatalf("unexpected action %q", req.Action)
		}
		return protocol.Response{}, nil
	}

	out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "capture_markdown",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out == nil || len(out.Content) == 0 {
		t.Fatalf("expected tool output")
	}
}

func TestRunMCPAgentRunToolDispatchesSnapshot(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool { return false }
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		ok := true
		switch req.Action {
		case "ping":
			return testPingResponse(t, req.ID, "snapshot"), nil
		case "snapshot":
			data, _ := json.Marshal(map[string]any{
				"text":            "@e1 heading \"Example\"",
				"refs":            map[string]any{"@e1": map[string]any{"role": "heading", "name": "Example"}},
				"refs_valid":      true,
				"refs_generation": float64(4),
			})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
		default:
			t.Fatalf("unexpected action %q", req.Action)
		}
		return protocol.Response{}, nil
	}

	out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "snapshot",
		"args": map[string]any{
			"selector": "main",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out == nil || len(out.Content) == 0 {
		t.Fatalf("expected tool output")
	}
}

func TestRunMCPAgentRunToolDispatchesSnapshotDiff(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool { return false }
	snapCalls := 0
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		ok := true
		switch req.Action {
		case "ping":
			return testPingResponse(t, req.ID, "snapshot"), nil
		case "snapshot":
			snapCalls++
			if snapCalls == 1 {
				data, _ := json.Marshal(map[string]any{
					"text":            "@e1 heading \"Hello\"",
					"refs":            map[string]any{"@e1": map[string]any{"role": "heading", "name": "Hello"}},
					"refs_valid":      true,
					"refs_generation": float64(1),
				})
				return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
			}
			data, _ := json.Marshal(map[string]any{
				"text":            "@e1 heading \"Hello\"\n@e2 link \"Docs\"",
				"refs":            map[string]any{"@e1": map[string]any{"role": "heading", "name": "Hello"}, "@e2": map[string]any{"role": "link", "name": "Docs"}},
				"refs_valid":      true,
				"refs_generation": float64(2),
			})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
		default:
			t.Fatalf("unexpected action %q", req.Action)
		}
		return protocol.Response{}, nil
	}

	first, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "snapshot_diff",
	})
	if err != nil {
		t.Fatalf("unexpected first call error: %v", err)
	}
	firstText := mustMCPTextResult(t, first)
	if !strings.Contains(firstText, `"has_previous": false`) {
		t.Fatalf("expected baseline response, got %s", firstText)
	}

	second, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "snapshot_diff",
	})
	if err != nil {
		t.Fatalf("unexpected second call error: %v", err)
	}
	secondText := mustMCPTextResult(t, second)
	if !strings.Contains(secondText, `"has_previous": true`) {
		t.Fatalf("expected has_previous true, got %s", secondText)
	}
	if !strings.Contains(secondText, `"added": 1`) {
		t.Fatalf("expected line diff added count, got %s", secondText)
	}
}

func TestRunMCPAgentRunToolDispatchesSnapshotDiffExplicit(t *testing.T) {
	out, err := runMCPAgentRunTool(context.Background(), nil, map[string]any{
		"command": "snapshot_diff",
		"args": map[string]any{
			"from": map[string]any{
				"text":            "@e1 heading \"Old\"",
				"refs":            map[string]any{"@e1": map[string]any{"role": "heading", "name": "Old"}},
				"refs_generation": float64(10),
				"refs_valid":      true,
			},
			"to": map[string]any{
				"text":            "@e1 heading \"New\"",
				"refs":            map[string]any{"@e1": map[string]any{"role": "heading", "name": "New"}},
				"refs_generation": float64(11),
				"refs_valid":      true,
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := mustMCPTextResult(t, out)
	if !strings.Contains(text, `"mode": "explicit"`) {
		t.Fatalf("expected explicit mode, got %s", text)
	}
	if !strings.Contains(text, `"to_generation": 11`) {
		t.Fatalf("expected generation metadata, got %s", text)
	}
}

func TestRunMCPAgentRunToolDispatchesCaptureScreenshot(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool { return false }
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		ok := true
		switch req.Action {
		case "ping":
			return testPingResponse(t, req.ID, "capture-screenshot"), nil
		case "capture-screenshot":
			data, _ := json.Marshal(map[string]any{
				"mode":           "binary",
				"content_type":   "image/png",
				"content_base64": "AQID",
				"text":           "shot",
			})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
		default:
			t.Fatalf("unexpected action %q", req.Action)
		}
		return protocol.Response{}, nil
	}

	out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "capture_screenshot",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out == nil || len(out.Content) == 0 {
		t.Fatalf("expected tool output")
	}
}

func TestRunMCPAgentRunToolDispatchesCapturePDF(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool { return false }
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		ok := true
		switch req.Action {
		case "ping":
			return testPingResponse(t, req.ID, "capture-pdf"), nil
		case "capture-pdf":
			data, _ := json.Marshal(map[string]any{
				"mode":           "binary",
				"content_type":   "application/pdf",
				"content_base64": "JVBERg==",
				"text":           "pdf",
			})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
		default:
			t.Fatalf("unexpected action %q", req.Action)
		}
		return protocol.Response{}, nil
	}

	out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "capture_pdf",
	})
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

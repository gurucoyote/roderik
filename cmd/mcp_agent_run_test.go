package cmd

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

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

func TestRunMCPAgentRunToolRejectsInvalidArgsType(t *testing.T) {
	_, err := runMCPAgentRunTool(context.Background(), nil, map[string]any{
		"command": "duck",
		"args":    123,
	})
	if err == nil || !strings.Contains(err.Error(), "args must be an object") {
		t.Fatalf("expected args type error, got %v", err)
	}
}

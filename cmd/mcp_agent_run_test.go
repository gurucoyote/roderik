package cmd

import (
	"context"
	"encoding/json"
	"reflect"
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

func TestRunMCPAgentRunToolDispatchesInteractionCommands(t *testing.T) {
	tests := []struct {
		name       string
		command    string
		daemon     string
		args       map[string]any
		wantFields []string
	}{
		{name: "click", command: "click", daemon: "click", args: map[string]any{"target": "@e1"}, wantFields: []string{`"target": "@e1"`, `"refs_valid": true`}},
		{name: "mouse_move", command: "mouse_move", daemon: "mouse-move", args: map[string]any{"x": 120.0, "y": 240.0}, wantFields: []string{`"x": 120`, `"y": 240`}},
		{name: "mouse_click", command: "mouse_click", daemon: "mouse-click", args: map[string]any{"x": 120.0, "y": 240.0, "button": "right", "count": 2.0}, wantFields: []string{`"button": "right"`, `"count": 2`}},
		{name: "fill", command: "fill", daemon: "fill", args: map[string]any{"target": "@e2", "text": "hello"}, wantFields: []string{`"target": "@e2"`, `"refs_generation": 3`}},
		{name: "type", command: "type", daemon: "type", args: map[string]any{"target": "@e2", "text": "hello"}, wantFields: []string{`"target": "@e2"`, `"refs_generation": 3`}},
		{name: "press", command: "press", daemon: "press", args: map[string]any{"key": "Enter"}, wantFields: []string{`"key": "Enter"`, `"refs_generation": 3`}},
		{name: "wait", command: "wait", daemon: "wait", args: map[string]any{"refs_valid": true}, wantFields: []string{`"refs_valid": true`}},
		{name: "analyze_form", command: "analyze_form", daemon: "analyze-form", args: map[string]any{"selector": "#login"}, wantFields: []string{`"selector": "#login"`, `"refs_generation": 3`}},
		{name: "fill_form", command: "fill_form", daemon: "fill-form", args: map[string]any{"selector": "#signup", "values": map[string]any{"Email": "a@b.com"}, "submit": true}, wantFields: []string{`"selector": "#signup"`, `"Email": "a@b.com"`, `"submit": true`}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rt := newTestMCPRuntime(tc.daemon)
			rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
				ok := true
				if req.Action != tc.daemon {
					t.Fatalf("unexpected action %q", req.Action)
				}
				var params map[string]any
				if err := json.Unmarshal(req.Params, &params); err != nil {
					t.Fatalf("decode params: %v", err)
				}
				for key, want := range tc.args {
					if !reflect.DeepEqual(params[key], want) {
						t.Fatalf("unexpected %s: got %#v want %#v", key, params[key], want)
					}
				}
				resp := map[string]any{"refs_valid": true, "refs_generation": float64(3)}
				for key, value := range tc.args {
					resp[key] = value
				}
				data, _ := json.Marshal(resp)
				return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
			}

			out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{"command": tc.command, "args": tc.args})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			text := mustMCPTextResult(t, out)
			for _, want := range tc.wantFields {
				if !strings.Contains(text, want) {
					t.Fatalf("expected %q in output %s", want, text)
				}
			}
		})
	}
}

func TestRunMCPAgentRunToolDispatchesSessionCommands(t *testing.T) {
	tests := []struct {
		name       string
		command    string
		daemon     string
		args       map[string]any
		response   map[string]any
		wantFields []string
	}{
		{name: "pages", command: "pages", daemon: "pages", args: map[string]any{}, response: map[string]any{"pages": []map[string]any{{"index": 0, "title": "Example", "url": "https://example.com"}}, "refs_valid": true}, wantFields: []string{`"pages"`, `"title": "Example"`}},
		{name: "use", command: "use", daemon: "use", args: map[string]any{"index": float64(1)}, response: map[string]any{"target_id": "target-1", "title": "Example", "url": "https://example.com", "refs_generation": float64(4)}, wantFields: []string{`"target_id": "target-1"`, `"title": "Example"`}},
		{name: "sync", command: "sync", daemon: "sync", args: map[string]any{"query": "Example"}, response: map[string]any{"query": "Example", "target_id": "target-1", "title": "Example", "url": "https://example.com"}, wantFields: []string{`"query": "Example"`, `"target_id": "target-1"`}},
		{name: "bring_to_front", command: "bring_to_front", daemon: "bring-to-front", args: map[string]any{}, response: map[string]any{"brought_to_front": true}, wantFields: []string{`"brought_to_front": true`}},
		{name: "close_tab", command: "close_tab", daemon: "close-tab", args: map[string]any{"index": float64(1)}, response: map[string]any{"target_id": "target-1", "closed": true}, wantFields: []string{`"closed": true`, `"target_id": "target-1"`}},
		{name: "close_empty", command: "close_empty", daemon: "close-empty", args: map[string]any{}, response: map[string]any{"closed_count": float64(2), "closed_ids": []string{"a", "b"}}, wantFields: []string{`"closed_count": 2`, `"closed_ids"`}},
		{name: "cleanup", command: "cleanup", daemon: "cleanup", args: map[string]any{}, response: map[string]any{"verified": true, "closed_count": float64(1)}, wantFields: []string{`"verified": true`, `"closed_count": 1`}},
		{name: "ping", command: "ping", daemon: "ping", args: map[string]any{}, response: map[string]any{"message": "pong", "protocol_version": "1"}, wantFields: []string{`"message": "pong"`, `"protocol_version": "1"`}},
		{name: "close", command: "close", daemon: "close", args: map[string]any{}, response: map[string]any{"closed": true}, wantFields: []string{`"closed": true`}},
		{name: "get", command: "get", daemon: "get", args: map[string]any{"field": "title"}, response: map[string]any{"field": "title", "value": "Example Domain"}, wantFields: []string{`"field": "title"`, `"value": "Example Domain"`}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rt := newTestMCPRuntime(tc.daemon)
			rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
				ok := true
				if req.Action != tc.daemon {
					t.Fatalf("unexpected action %q", req.Action)
				}
				var params map[string]any
				if err := json.Unmarshal(req.Params, &params); err != nil {
					t.Fatalf("decode params: %v", err)
				}
				for key, want := range tc.args {
					if !reflect.DeepEqual(params[key], want) {
						t.Fatalf("unexpected %s: got %#v want %#v", key, params[key], want)
					}
				}
				data, _ := json.Marshal(tc.response)
				return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
			}

			out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{"command": tc.command, "args": tc.args})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			text := mustMCPTextResult(t, out)
			for _, want := range tc.wantFields {
				if !strings.Contains(text, want) {
					t.Fatalf("expected %q in output %s", want, text)
				}
			}
		})
	}
}

func TestRunMCPAgentRunToolSessionCommandReturnsDaemonErrors(t *testing.T) {
	rt := newTestMCPRuntime("use")
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		return protocol.Response{Version: protocol.Version, ID: req.ID, Error: "use: target_id or index required"}
	}
	out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "use",
		"args":    map[string]any{},
	})
	if err == nil || !strings.Contains(err.Error(), "target_id or index required") {
		t.Fatalf("expected daemon validation error, got out=%#v err=%v", out, err)
	}
}

func TestRunMCPAgentRunToolInteractionCommandReturnsDaemonErrors(t *testing.T) {
	rt := newTestMCPRuntime("click", "mouse-move")
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		switch req.Action {
		case "mouse-move":
			return protocol.Response{Version: protocol.Version, ID: req.ID, Error: "mouse-move: x and y required"}
		default:
			return daemon.DispatchRequest(ctx, s, cfg, req)
		}
	}
	out, err := runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "click",
		"args":    map[string]any{},
	})
	if err == nil || !strings.Contains(err.Error(), "target required") {
		t.Fatalf("expected daemon validation error, got out=%#v err=%v", out, err)
	}
	out, err = runMCPAgentRunTool(context.Background(), rt, map[string]any{
		"command": "mouse_move",
		"args":    map[string]any{},
	})
	if err == nil || !strings.Contains(err.Error(), "x and y required") {
		t.Fatalf("expected coordinate validation error, got out=%#v err=%v", out, err)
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

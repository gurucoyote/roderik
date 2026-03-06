package cmd

import (
	"context"
	"encoding/json"
	"testing"

	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
)

func TestRunMCPLoadURLToolDispatchesOpen(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeHeadless)
	rt.actions = map[string]struct{}{"open": {}}
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		ok := true
		switch req.Action {
		case "open":
			var params map[string]any
			_ = json.Unmarshal(req.Params, &params)
			if params["url"] != "https://example.com" {
				t.Fatalf("unexpected open params %#v", params)
			}
			data, _ := json.Marshal(map[string]any{"url": "https://example.com"})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
		default:
			t.Fatalf("unexpected action %q", req.Action)
			return protocol.Response{}
		}
	}

	out, err := runMCPLoadURLTool(context.Background(), rt, map[string]any{"url": "https://example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "navigated to https://example.com" {
		t.Fatalf("unexpected output %q", out)
	}
}

func TestRunMCPGetHTMLToolWithURLDispatchesOpenThenContent(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeHeadless)
	rt.actions = map[string]struct{}{"open": {}, "content": {}}
	actions := []string{}
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		ok := true
		actions = append(actions, req.Action)
		switch req.Action {
		case "open":
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok}
		case "content":
			data, _ := json.Marshal(map[string]any{"html": "<html></html>"})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
		default:
			t.Fatalf("unexpected action %q", req.Action)
			return protocol.Response{}
		}
	}

	out, err := runMCPGetHTMLTool(context.Background(), rt, map[string]any{"url": "https://example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "<html></html>" {
		t.Fatalf("unexpected html %q", out)
	}
	if len(actions) != 2 || actions[0] != "open" || actions[1] != "content" {
		t.Fatalf("unexpected action sequence %#v", actions)
	}
}

func TestRunMCPRunJSToolDispatchesEvaluate(t *testing.T) {
	rt := newMCPDaemonRuntime(mcpRuntimeHeadless)
	rt.actions = map[string]struct{}{"evaluate": {}}
	rt.dispatch = func(ctx context.Context, s *daemon.Session, cfg daemon.Config, req protocol.Request) protocol.Response {
		ok := true
		switch req.Action {
		case "evaluate":
			var params map[string]any
			_ = json.Unmarshal(req.Params, &params)
			if params["script"] != "(() => 1)()" {
				t.Fatalf("unexpected evaluate params %#v", params)
			}
			data, _ := json.Marshal(map[string]any{"result": map[string]any{"ok": true}})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}
		default:
			t.Fatalf("unexpected action %q", req.Action)
			return protocol.Response{}
		}
	}

	out, err := runMCPRunJSTool(context.Background(), rt, map[string]any{"script": "(() => 1)()"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != `{"ok":true}` {
		t.Fatalf("unexpected js output %q", out)
	}
}

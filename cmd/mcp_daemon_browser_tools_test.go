package cmd

import (
	"context"
	"encoding/json"
	"testing"

	"roderik/internal/agent/client"
	"roderik/internal/agent/protocol"
)

func TestRunMCPLoadURLToolDispatchesOpen(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool { return false }
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		ok := true
		switch req.Action {
		case "ping":
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok}, nil
		case "open":
			var params map[string]any
			_ = json.Unmarshal(req.Params, &params)
			if params["url"] != "https://example.com" {
				t.Fatalf("unexpected open params %#v", params)
			}
			data, _ := json.Marshal(map[string]any{"url": "https://example.com"})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
		default:
			t.Fatalf("unexpected action %q", req.Action)
			return protocol.Response{}, nil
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
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool { return false }
	actions := []string{}
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		ok := true
		actions = append(actions, req.Action)
		switch req.Action {
		case "ping":
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok}, nil
		case "open":
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok}, nil
		case "content":
			data, _ := json.Marshal(map[string]any{"html": "<html></html>"})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
		default:
			t.Fatalf("unexpected action %q", req.Action)
			return protocol.Response{}, nil
		}
	}

	out, err := runMCPGetHTMLTool(context.Background(), rt, map[string]any{"url": "https://example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "<html></html>" {
		t.Fatalf("unexpected html %q", out)
	}
	if len(actions) < 4 || actions[1] != "open" || actions[2] != "ping" || actions[3] != "content" {
		t.Fatalf("unexpected action sequence %#v", actions)
	}
}

func TestRunMCPRunJSToolDispatchesEvaluate(t *testing.T) {
	rt := newMCPDaemonRuntime()
	rt.reachable = func(session string) bool { return false }
	rt.send = func(ctx context.Context, cfg client.Config, req protocol.Request) (protocol.Response, error) {
		ok := true
		switch req.Action {
		case "ping":
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok}, nil
		case "evaluate":
			var params map[string]any
			_ = json.Unmarshal(req.Params, &params)
			if params["script"] != "(() => 1)()" {
				t.Fatalf("unexpected evaluate params %#v", params)
			}
			data, _ := json.Marshal(map[string]any{"result": map[string]any{"ok": true}})
			return protocol.Response{Version: protocol.Version, ID: req.ID, Success: &ok, Data: data}, nil
		default:
			t.Fatalf("unexpected action %q", req.Action)
			return protocol.Response{}, nil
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

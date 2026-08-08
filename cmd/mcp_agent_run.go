package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

func runMCPAgentRunTool(ctx context.Context, runtime *mcpDaemonRuntime, input map[string]any) (*mcp.CallToolResult, error) {
	command := normalizeMCPAgentCommandName(stringArgFromAny(input["command"]))
	if command == "" {
		return nil, fmt.Errorf("agent_run: command is required")
	}
	if _, ok := findMCPAgentCommand(command); !ok {
		suggestions := closestSuggestions(command, mcpAgentCommandNames(), 3)
		if len(suggestions) == 0 {
			return nil, fmt.Errorf("agent_run: unknown command %q; call agent_help for available commands", command)
		}
		if len(suggestions) == 1 {
			return nil, fmt.Errorf("agent_run: unknown command %q; did you mean %q?", command, suggestions[0])
		}
		return nil, fmt.Errorf("agent_run: unknown command %q; did you mean one of %q?", command, strings.Join(suggestions, `", "`))
	}

	args, err := extractMCPAgentRunArgs(input["args"])
	if err != nil {
		return nil, fmt.Errorf("agent_run: %w", err)
	}

	if backend := strings.TrimSpace(stringArgFromAny(input["backend"])); backend != "" {
		return nil, fmt.Errorf("agent_run: backend override is not supported in single-backend MCP server")
	}
	if err := rejectMCPRoutingOverride(args); err != nil {
		return nil, fmt.Errorf("agent_run: %w", err)
	}

	switch command {
	case "load_url":
		text, err := runMCPLoadURLTool(ctx, runtime, args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "get_html":
		text, err := runMCPGetHTMLTool(ctx, runtime, args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "run_js":
		text, err := runMCPRunJSTool(ctx, runtime, args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "snapshot":
		text, err := runMCPSnapshotTool(ctx, runtime, args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "click":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "click", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "mouse_move":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "mouse-move", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "mouse_click":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "mouse-click", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "fill":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "fill", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "detect_changes":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "detect-changes", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "scroll_into_view":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "scroll-into-view", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "fill_form_cdp":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "fill-form-cdp", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "analyze_form":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "analyze-form", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "fill_form":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "fill-form", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "type":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "type", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "press":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "press", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "wait":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "wait", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "pages":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "pages", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "use":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "use", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "sync":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "sync", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "bring_to_front":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "bring-to-front", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "close_tab":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "close-tab", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "close_empty":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "close-empty", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "cleanup":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "cleanup", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "ping":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "ping", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "close":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "close", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "get":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "get", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "snapshot_diff":
		text, err := runMCPSnapshotDiffTool(ctx, runtime, args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "capture_markdown":
		text, err := runMCPCaptureMarkdownTool(ctx, runtime, args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "capture_screenshot":
		return runMCPCaptureScreenshotTool(ctx, runtime, args)
	case "capture_pdf":
		return runMCPCapturePDFTool(ctx, runtime, args)
	case "network_list":
		text, err := runMCPNetworkListTool(ctx, runtime, args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "network_save":
		return runMCPNetworkSaveTool(ctx, runtime, args)
	case "network_set_logging":
		text, err := runMCPNetworkSetLoggingTool(ctx, runtime, args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "duck":
		text, err := runMCPDuckTool(args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "yttrans":
		text, err := runMCPYTTransTool(args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	case "macro":
		text, err := runMCPJSONDaemonTool(ctx, runtime, "macro", args)
		if err != nil {
			return nil, err
		}
		return mcp.NewToolResultText(text), nil
	default:
		return nil, fmt.Errorf("agent_run: command %q not implemented", command)
	}
}

func normalizeMCPAgentCommandName(command string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(command)), "-", "_")
}

func extractMCPAgentRunArgs(raw any) (map[string]any, error) {
	if raw == nil {
		return map[string]any{}, nil
	}
	args, ok := raw.(map[string]any)
	if ok {
		out := make(map[string]any, len(args))
		for key, value := range args {
			out[key] = value
		}
		return out, nil
	}
	if asString, ok := raw.(string); ok {
		trimmed := strings.TrimSpace(asString)
		if trimmed == "" {
			return map[string]any{}, nil
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
			return parsed, nil
		}
	}
	return nil, fmt.Errorf("args must be an object")
}

func mcpAgentCommandNames() []string {
	registry := mcpAgentCommandRegistry()
	out := make([]string, 0, len(registry))
	for _, capability := range registry {
		out = append(out, capability.Command)
	}
	return out
}

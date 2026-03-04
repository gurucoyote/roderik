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
		if existing := strings.TrimSpace(stringArgFromAny(args["backend"])); existing != "" && existing != backend {
			return nil, fmt.Errorf("agent_run: backend mismatch between top-level and args")
		}
		args["backend"] = backend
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

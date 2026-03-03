package cmd

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type mcpAgentCommandCapability struct {
	Command         string         `json:"command"`
	Summary         string         `json:"summary"`
	Execution       string         `json:"execution"`
	BackendOverride bool           `json:"backend_override"`
	DaemonAction    string         `json:"daemon_action,omitempty"`
	Params          map[string]any `json:"params,omitempty"`
	Examples        []string       `json:"examples,omitempty"`
}

func mcpAgentCommandRegistry() []mcpAgentCommandCapability {
	commands := []mcpAgentCommandCapability{
		{
			Command:         "load_url",
			Summary:         "Navigate browser to URL",
			Execution:       "daemon",
			BackendOverride: true,
			DaemonAction:    "open",
			Params: map[string]any{
				"url": map[string]any{"type": "string", "required": true},
			},
			Examples: []string{
				`{"command":"load_url","args":{"url":"https://example.com"}}`,
			},
		},
		{
			Command:         "get_html",
			Summary:         "Get current page HTML content",
			Execution:       "daemon",
			BackendOverride: true,
			DaemonAction:    "content",
			Params: map[string]any{
				"url": map[string]any{"type": "string", "required": false},
			},
			Examples: []string{
				`{"command":"get_html"}`,
				`{"command":"get_html","args":{"url":"https://example.com"}}`,
			},
		},
		{
			Command:         "run_js",
			Summary:         "Evaluate JavaScript in current page context",
			Execution:       "daemon",
			BackendOverride: true,
			DaemonAction:    "evaluate",
			Params: map[string]any{
				"script":     map[string]any{"type": "string", "required": true},
				"showErrors": map[string]any{"type": "boolean", "required": false},
			},
			Examples: []string{
				`{"command":"run_js","args":{"script":"(() => document.title)()"}}`,
			},
		},
		{
			Command:         "capture_markdown",
			Summary:         "Capture page content as Markdown",
			Execution:       "daemon",
			BackendOverride: true,
			DaemonAction:    "capture-markdown",
			Params: map[string]any{
				"url": map[string]any{"type": "string", "required": false},
			},
			Examples: []string{
				`{"command":"capture_markdown"}`,
				`{"command":"capture_markdown","args":{"url":"https://example.com"}}`,
			},
		},
		{
			Command:         "network_list",
			Summary:         "List captured network entries with filters",
			Execution:       "daemon",
			BackendOverride: true,
			DaemonAction:    "network-list",
			Examples: []string{
				`{"command":"network_list","args":{"type":["Media"],"mime":["audio"],"limit":20}}`,
			},
		},
		{
			Command:         "network_save",
			Summary:         "Save or return body for captured network request",
			Execution:       "daemon",
			BackendOverride: true,
			DaemonAction:    "network-save",
			Params: map[string]any{
				"request_id": map[string]any{"type": "string", "required": true},
			},
			Examples: []string{
				`{"command":"network_save","args":{"request_id":"req-123","return":"file"}}`,
			},
		},
		{
			Command:         "network_set_logging",
			Summary:         "Enable, disable, or query network logging state",
			Execution:       "daemon",
			BackendOverride: true,
			DaemonAction:    "network-set-logging",
			Examples: []string{
				`{"command":"network_set_logging","args":{"enabled":true}}`,
			},
		},
		{
			Command:         "duck",
			Summary:         "Run DuckDuckGo search",
			Execution:       "client-only",
			BackendOverride: false,
			Params: map[string]any{
				"query": map[string]any{"type": "string", "required": true},
				"num":   map[string]any{"type": "number", "required": false},
			},
			Examples: []string{
				`{"command":"duck","args":{"query":"golang mcp","num":5}}`,
			},
		},
		{
			Command:         "yttrans",
			Summary:         "Download and return YouTube transcript",
			Execution:       "client-only",
			BackendOverride: false,
			Params: map[string]any{
				"url":           map[string]any{"type": "string", "required": true},
				"language":      map[string]any{"type": "string", "required": false},
				"output_folder": map[string]any{"type": "string", "required": false},
			},
			Examples: []string{
				`{"command":"yttrans","args":{"url":"https://youtu.be/abcdefghijk","language":"en"}}`,
			},
		},
	}
	sort.Slice(commands, func(i, j int) bool {
		return commands[i].Command < commands[j].Command
	})
	return commands
}

func findMCPAgentCommand(command string) (mcpAgentCommandCapability, bool) {
	name := strings.TrimSpace(command)
	if name == "" {
		return mcpAgentCommandCapability{}, false
	}
	for _, capability := range mcpAgentCommandRegistry() {
		if capability.Command == name {
			return capability, true
		}
	}
	return mcpAgentCommandCapability{}, false
}

func runMCPAgentHelpTool(args map[string]any) (string, error) {
	command := strings.TrimSpace(stringArgFromAny(args["command"]))
	payload := map[string]any{
		"interface": "agent_help",
	}
	if command != "" {
		capability, ok := findMCPAgentCommand(command)
		if !ok {
			return "", fmt.Errorf("agent_help: unknown command %q", command)
		}
		payload["command"] = capability
	} else {
		payload["commands"] = mcpAgentCommandRegistry()
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", fmt.Errorf("agent_help: marshal response: %w", err)
	}
	return string(raw), nil
}

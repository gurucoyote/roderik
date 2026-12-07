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
			BackendOverride: false,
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
			BackendOverride: false,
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
			BackendOverride: false,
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
			Command:         "snapshot",
			Summary:         "Capture ref-aware accessibility snapshot",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "snapshot",
			Params: map[string]any{
				"interactive": map[string]any{"type": "boolean", "required": false},
				"cursor":      map[string]any{"type": "boolean", "required": false},
				"compact":     map[string]any{"type": "boolean", "required": false},
				"depth":       map[string]any{"type": "number", "required": false},
				"selector":    map[string]any{"type": "string", "required": false},
				"mode":        map[string]any{"type": "string", "required": false, "description": "Semantic filter: form, dialog, navigation, headings, visible-only"},
			},
			Examples: []string{
				`{"command":"snapshot"}`,
				`{"command":"snapshot","args":{"selector":"main","depth":3}}`,
				`{"command":"snapshot","args":{"mode":"form"}}`,
			},
		},
		{
			Command:         "snapshot_diff",
			Summary:         "Diff snapshot changes across steps",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "snapshot",
			Params: map[string]any{
				"from":              map[string]any{"type": "object", "required": false},
				"to":                map[string]any{"type": "object", "required": false},
				"ignore_roles":      map[string]any{"type": "array", "required": false},
				"ignore_selectors":  map[string]any{"type": "array", "required": false},
				"ignore_text_regex": map[string]any{"type": "array", "required": false},
				"max_items":         map[string]any{"type": "number", "required": false},
			},
			Examples: []string{
				`{"command":"snapshot_diff"}`,
				`{"command":"snapshot_diff","args":{"ignore_text_regex":["\\d{2}:\\d{2}"],"ignore_roles":["StaticText"]}}`,
				`{"command":"snapshot_diff","args":{"from":{"text":"@e1 heading \"Old\"","refs_generation":3},"to":{"text":"@e1 heading \"New\"","refs_generation":4}}}`,
			},
		},
		{
			Command:         "capture_markdown",
			Summary:         "Capture page content as Markdown",
			Execution:       "daemon",
			BackendOverride: false,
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
			Command:         "capture_screenshot",
			Summary:         "Capture screenshot from current page",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "capture-screenshot",
			Params: map[string]any{
				"url":       map[string]any{"type": "string", "required": false},
				"selector":  map[string]any{"type": "string", "required": false},
				"full_page": map[string]any{"type": "boolean", "required": false},
				"scroll":    map[string]any{"type": "boolean", "required": false},
				"format":    map[string]any{"type": "string", "required": false},
				"quality":   map[string]any{"type": "number", "required": false},
				"return":    map[string]any{"type": "string", "required": false},
				"output":    map[string]any{"type": "string", "required": false},
			},
			Examples: []string{
				`{"command":"capture_screenshot","args":{"full_page":true}}`,
				`{"command":"capture_screenshot","args":{"url":"https://example.com","return":"file","output":"captures/example.png"}}`,
			},
		},
		{
			Command:         "capture_pdf",
			Summary:         "Capture PDF from current page",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "capture-pdf",
			Params: map[string]any{
				"url":                  map[string]any{"type": "string", "required": false},
				"landscape":            map[string]any{"type": "boolean", "required": false},
				"header_footer":        map[string]any{"type": "boolean", "required": false},
				"background":           map[string]any{"type": "boolean", "required": false},
				"prefer_css_page_size": map[string]any{"type": "boolean", "required": false},
				"tagged":               map[string]any{"type": "boolean", "required": false},
				"outline":              map[string]any{"type": "boolean", "required": false},
				"scale":                map[string]any{"type": "number", "required": false},
				"paper_width":          map[string]any{"type": "number", "required": false},
				"paper_height":         map[string]any{"type": "number", "required": false},
				"margin_top":           map[string]any{"type": "number", "required": false},
				"margin_bottom":        map[string]any{"type": "number", "required": false},
				"margin_left":          map[string]any{"type": "number", "required": false},
				"margin_right":         map[string]any{"type": "number", "required": false},
				"return":               map[string]any{"type": "string", "required": false},
				"output":               map[string]any{"type": "string", "required": false},
			},
			Examples: []string{
				`{"command":"capture_pdf"}`,
				`{"command":"capture_pdf","args":{"url":"https://example.com","return":"file","output":"captures/example.pdf"}}`,
			},
		},
		{
			Command:         "click",
			Summary:         "Click a selector or @ref target",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "click",
			Params: map[string]any{
				"target": map[string]any{"type": "string", "required": true},
			},
			Examples: []string{
				`{"command":"click","args":{"target":"@e1"}}`,
			},
		},
		{
			Command:         "mouse_move",
			Summary:         "Move the mouse to absolute page coordinates",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "mouse-move",
			Params: map[string]any{
				"x": map[string]any{"type": "number", "required": true},
				"y": map[string]any{"type": "number", "required": true},
			},
			Examples: []string{
				`{"command":"mouse_move","args":{"x":120,"y":240}}`,
			},
		},
		{
			Command:         "mouse_click",
			Summary:         "Click absolute page coordinates",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "mouse-click",
			Params: map[string]any{
				"x":      map[string]any{"type": "number", "required": true},
				"y":      map[string]any{"type": "number", "required": true},
				"button": map[string]any{"type": "string", "required": false},
				"count":  map[string]any{"type": "number", "required": false},
				"retry":  map[string]any{"type": "number", "required": false},
			},
			Examples: []string{
				`{"command":"mouse_click","args":{"x":120,"y":240}}`,
				`{"command":"mouse_click","args":{"x":120,"y":240,"retry":3}}`,
				`{"command":"mouse_click","args":{"x":120,"y":240,"button":"right","count":2}}`,
			},
		},
		{
			Command:         "fill",
			Summary:         "Fill a selector or @ref target with text",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "fill",
			Params: map[string]any{
				"target": map[string]any{"type": "string", "required": true},
				"text":   map[string]any{"type": "string", "required": true},
			},
			Examples: []string{
				`{"command":"fill","args":{"target":"@e2","text":"hello"}}`,
			},
		},
		{
			Command:         "type",
			Summary:         "Type into a selector or @ref target",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "type",
			Params: map[string]any{
				"target": map[string]any{"type": "string", "required": true},
				"text":   map[string]any{"type": "string", "required": true},
			},
			Examples: []string{
				`{"command":"type","args":{"target":"@e2","text":"hello"}}`,
			},
		},
		{
			Command:         "press",
			Summary:         "Press a keyboard key in the current page",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "press",
			Params: map[string]any{
				"key": map[string]any{"type": "string", "required": true},
			},
			Examples: []string{
				`{"command":"press","args":{"key":"Enter"}}`,
			},
		},
		{
			Command:         "wait",
			Summary:         "Wait for selector/url/text/load/js/refs-valid conditions",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "wait",
			Params: map[string]any{
				"selector":   map[string]any{"type": "string", "required": false},
				"ms":         map[string]any{"type": "number", "required": false},
				"url":        map[string]any{"type": "string", "required": false},
				"text":       map[string]any{"type": "string", "required": false},
				"load":       map[string]any{"type": "string", "required": false},
				"fn":         map[string]any{"type": "string", "required": false},
				"refs_valid": map[string]any{"type": "boolean", "required": false},
			},
			Examples: []string{
				`{"command":"wait","args":{"selector":"main"}}`,
				`{"command":"wait","args":{"refs_valid":true}}`,
			},
		},
		{
			Command:         "pages",
			Summary:         "List open pages and tabs",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "pages",
			Examples: []string{
				`{"command":"pages"}`,
			},
		},
		{
			Command:         "use",
			Summary:         "Switch the active page or tab",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "use",
			Params: map[string]any{
				"target_id": map[string]any{"type": "string", "required": false},
				"index":     map[string]any{"type": "number", "required": false},
			},
			Examples: []string{
				`{"command":"use","args":{"index":1}}`,
			},
		},
		{
			Command:         "sync",
			Summary:         "Sync the active page to a matching browser target",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "sync",
			Params: map[string]any{
				"query": map[string]any{"type": "string", "required": true},
			},
			Examples: []string{
				`{"command":"sync","args":{"query":"Example Domain"}}`,
			},
		},
		{
			Command:         "bring_to_front",
			Summary:         "Bring the active page or tab to the front",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "bring-to-front",
			Examples: []string{
				`{"command":"bring_to_front"}`,
			},
		},
		{
			Command:         "close_tab",
			Summary:         "Close the active page or a selected tab",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "close-tab",
			Params: map[string]any{
				"target_id": map[string]any{"type": "string", "required": false},
				"index":     map[string]any{"type": "number", "required": false},
			},
			Examples: []string{
				`{"command":"close_tab","args":{"index":1}}`,
			},
		},
		{
			Command:         "close_empty",
			Summary:         "Close blank or empty tabs",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "close-empty",
			Examples: []string{
				`{"command":"close_empty"}`,
			},
		},
		{
			Command:         "cleanup",
			Summary:         "Run best-effort browser session cleanup",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "cleanup",
			Examples: []string{
				`{"command":"cleanup"}`,
			},
		},
		{
			Command:         "ping",
			Summary:         "Check daemon and session health",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "ping",
			Examples: []string{
				`{"command":"ping"}`,
			},
		},
		{
			Command:         "close",
			Summary:         "Close the daemon session or browser",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "close",
			Examples: []string{
				`{"command":"close"}`,
			},
		},
		{
			Command:         "get",
			Summary:         "Get lightweight page state such as url or title",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "get",
			Params: map[string]any{
				"field":  map[string]any{"type": "string", "required": true},
				"target": map[string]any{"type": "string", "required": false},
			},
			Examples: []string{
				`{"command":"get","args":{"field":"title"}}`,
			},
		},
		{
			Command:         "network_list",
			Summary:         "List captured network entries with filters",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "network-list",
			Examples: []string{
				`{"command":"network_list","args":{"type":["Media"],"mime":["audio"],"limit":20}}`,
			},
		},
		{
			Command:         "network_save",
			Summary:         "Save or return body for captured network request",
			Execution:       "daemon",
			BackendOverride: false,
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
			BackendOverride: false,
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
		{
			Command:         "find-best",
			Summary:         "Find the best-matching page element for a semantic intent",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "find-best",
			Params: map[string]any{
				"intent": map[string]any{"type": "string", "required": true, "enum": "submit_form,accept_cookies,auth_action,next_step,pagination_next,dismiss,search_field,generic"},
				"scope":  map[string]any{"type": "string", "required": false},
			},
			Examples: []string{
				`{"command":"find-best","args":{"intent":"submit_form"}}`,
				`{"command":"find-best","args":{"intent":"accept_cookies","scope":"#cookie-banner"}}`,
			},
		},
		{
			Command:         "act",
			Summary:         "Execute a semantic action: find best element and click/focus it",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "act",
			Params: map[string]any{
				"intent": map[string]any{"type": "string", "required": true, "enum": "submit_form,accept_cookies,auth_action,next_step,pagination_next,dismiss,search_field,generic"},
				"scope":  map[string]any{"type": "string", "required": false},
			},
			Examples: []string{
				`{"command":"act","args":{"intent":"submit_form"}}`,
				`{"command":"act","args":{"intent":"search_field"}}`,
			},
		},
		{
			Command:         "settle",
			Summary:         "Wait for DOM to settle after an action, return compact page state",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "settle",
			Params: map[string]any{
				"timeout_ms":            map[string]any{"type": "integer", "required": false},
				"poll_ms":               map[string]any{"type": "integer", "required": false},
				"quiet_window_ms":       map[string]any{"type": "integer", "required": false},
				"check_focus_stability": map[string]any{"type": "boolean", "required": false},
			},
			Examples: []string{
				`{"command":"settle","args":{}}`,
				`{"command":"settle","args":{"timeout_ms":3000,"check_focus_stability":true}}`,
			},
		},
		{
			Command:         "analyze_form",
			Summary:         "Analyze form fields and structure on the current page",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "analyze-form",
			Params: map[string]any{
				"selector": map[string]any{"type": "string", "required": false},
			},
			Examples: []string{
				`{"command":"analyze_form","args":{}}`,
				`{"command":"analyze_form","args":{"selector":"#login"}}`,
			},
		},
		{
			Command:         "detect_changes",
			Summary:         "Snapshot DOM fingerprint and compare with previous call",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "detect-changes",
			Examples: []string{
				`{"command":"detect_changes"}`,
			},
		},
		{
			Command:         "scroll_into_view",
			Summary:         "Scroll element into view using CDP DOM.scrollIntoViewIfNeeded",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "scroll-into-view",
			Params: map[string]any{
				"selector": map[string]any{"type": "string", "required": true},
			},
			Examples: []string{
				`{"command":"scroll_into_view","args":{"selector":"#email"}}`,
				`{"command":"scroll_into_view","args":{"selector":"button.add-to-cart"}}`,
			},
		},
		{
			Command:         "fill_form_cdp",
			Summary:         "Fill form fields using only trusted CDP Input events (no JS dispatchEvent)",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "fill-form-cdp",
			Params: map[string]any{
				"values":   map[string]any{"type": "object", "required": true},
				"selector": map[string]any{"type": "string", "required": false},
				"submit":   map[string]any{"type": "boolean", "required": false},
			},
			Examples: []string{
				`{"command":"fill_form_cdp","args":{"values":{"Email":"a@b.com"}}}`,
				`{"command":"fill_form_cdp","args":{"selector":"#signup","values":{"Country":"DE"},"submit":true}}`,
			},
		},
		{
			Command:         "fill_form",
			Summary:         "Fill form fields by label/name/placeholder and optionally submit",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "fill-form",
			Params: map[string]any{
				"values":   map[string]any{"type": "object", "required": true},
				"selector": map[string]any{"type": "string", "required": false},
				"submit":   map[string]any{"type": "boolean", "required": false},
			},
			Examples: []string{
				`{"command":"fill_form","args":{"values":{"Email":"a@b.com","Password": "***"}}}`,
				`{"command":"fill_form","args":{"selector":"#signup","values":{"Country":"DE"},"submit":true}}`,
			},
		},
		{
			Command:         "macro",
			Summary:         "Execute JavaScript (ES5.1) in goja sandbox with 26 browser-automation globals. Prefer load_template() for template-based workflows — templates at ~/.hermes/skills/devops/roderik-goja-automation/templates/",
			Execution:       "daemon",
			BackendOverride: false,
			DaemonAction:    "macro",
			Params: map[string]any{
				"code": map[string]any{"type": "string", "required": true, "description": "JS code. Use load_template(name, params) for templates. Globals: open, click, press, mouse_click, fill_form_cdp, analyze_form, evaluate, snapshot, scroll_into_view, settle, wait, sleep, network_idle, retry, get, content, capture_markdown, screenshot, detect_changes, network_list, network_save, load_template, macro, log, assert, now"},
			},
			Examples: []string{
				`{"command":"macro","args":{"code":"open('https://example.com'); network_idle(); evaluate('document.title');"}}`,
				`{"command":"macro","args":{"code":"load_template('google-flights-search', {FROM:'NRT',TO:'MUC',DATE:'2027-04-28'});"}}`,
				`{"command":"macro","args":{"code":"retry(function(){click('.search');return detect_changes();},{attempts:3,delay:1000});"}}`,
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
	command := normalizeMCPAgentCommandName(stringArgFromAny(args["command"]))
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

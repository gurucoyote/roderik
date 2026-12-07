package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	duckclient "roderik/duckduck"
	"roderik/internal/agent/client"
	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
	"roderik/internal/buildinfo"
)

var (
	agentClientSession      string
	agentClientDaemonPath   string
	agentClientJSON         bool
	agentClientDebug        bool
	agentClientDesktop      bool
	agentClientProfile      string
	agentClientProfileTitle string
)

var searchDuckForAgentClient = searchDuck
var downloadTranscriptForAgentClient = DownloadAndProcessTranscript

var agentClientCmd = &cobra.Command{
	Use:   "agent-client <command> [args...]",
	Short: "Send one agent action to a daemon session",
	Long: `Run one action against an agent-daemon session.

This is the primary automation interface for Roderik.

Browser-coupled actions:
  open, snapshot, click, fill, type, press, wait, get, content, evaluate,
  pages, use, sync, close-tab, close-empty, cleanup, bring-to-front, close,
  mouse-move, mouse-click, scroll-into-view, settle, detect-changes,
  find-best, act, analyze-form, fill-form, fill-form-cdp, macro, ping

Network actions:
  network-list, network-save, network-set-logging, allow-downloads

Client-only actions (no browser/daemon required):
  duck, yttrans`,
	Example: `  # Open + snapshot + interact
  roderik agent-client open https://example.com
  roderik agent-client snapshot -i
  roderik agent-client click @e1

  # Wait for ref lifecycle events
  roderik agent-client wait --refs-invalid
  roderik agent-client wait --refs-valid

  # Extract content / run JS
  roderik agent-client content
  roderik agent-client evaluate "(() => document.title)()"

  # Network tooling
  roderik agent-client network-set-logging --enabled true
  roderik agent-client network-list --type Media --mime audio

  # Client-only helpers
  roderik agent-client duck "golang mcp"
  roderik agent-client yttrans https://youtu.be/abcdefghijk`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if handled, err := maybeHandleAgentClientHelp(cmd, args); handled || err != nil {
			return err
		}
		parsed, err := client.ParseCommand(args)
		if err != nil {
			if strings.Contains(err.Error(), "unknown command") {
				suggestions := closestSuggestions(args[0], agentClientKnownActions(), 3)
				return formatUnknownWithSuggestions("agent-client:", args[0], suggestions)
			}
			return err
		}
		if isClientOnlyAction(parsed.Action) {
			return runClientOnlyAction(cmd, parsed)
		}

		if agentClientDesktop && shouldDelegateDesktopToWindows() {
			if shouldRunDelegatedPreflight(parsed.Action) {
				if err := preflightDelegatedAgentClient(
					agentClientSession,
					agentClientDaemonPath,
					agentClientProfile,
					agentClientProfileTitle,
				); err != nil {
					return err
				}
			}
			delegateArgs := []string{"agent-client", "--desktop", "--session", agentClientSession}
			if agentClientDaemonPath != "" {
				delegateArgs = append(delegateArgs, "--daemon", agentClientDaemonPath)
			}
			if agentClientDebug {
				delegateArgs = append(delegateArgs, "--debug")
			}
			if agentClientJSON {
				delegateArgs = append(delegateArgs, "--json")
			}
			if agentClientProfile != "" {
				delegateArgs = append(delegateArgs, "--profile", agentClientProfile)
			}
			if agentClientProfileTitle != "" {
				delegateArgs = append(delegateArgs, "--profile-title", agentClientProfileTitle)
			}
			delegateBase := append([]string{}, delegateArgs...)
			delegateArgs = append(delegateArgs, args...)
			return runDelegatedAgentClient(cmd, delegateBase, delegateArgs, parsed.Action)
		}

		req := protocol.Request{
			Version: protocol.Version,
			ID:      fmt.Sprintf("r%d", time.Now().UnixNano()),
			Action:  parsed.Action,
		}
		if len(parsed.Params) > 0 {
			payload, err := json.Marshal(parsed.Params)
			if err != nil {
				return err
			}
			req.Params = payload
		}

		cfg := client.Config{
			Session:      agentClientSession,
			DaemonPath:   agentClientDaemonPath,
			Debug:        agentClientDebug,
			Desktop:      agentClientDesktop,
			Profile:      agentClientProfile,
			ProfileTitle: agentClientProfileTitle,
		}
		warning := checkVersion(cmd.Context(), cfg)
		resp, err := client.Send(cmd.Context(), cfg, req)
		if err != nil {
			return err
		}

		out := cmd.OutOrStdout()
		if agentClientJSON {
			if warning != nil {
				return encodeJSONWithWarning(out, resp, warning)
			}
			return protocol.EncodeResponse(out, resp)
		}

		if resp.Success == nil || !*resp.Success {
			return fmt.Errorf("%s", resp.Error)
		}
		if warning != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "[agent] %s\n", warning.Message)
		}
		warnIfRefsInvalid(cmd.ErrOrStderr(), resp)
		if len(resp.Data) > 0 {
			_, _ = fmt.Fprintln(out, string(resp.Data))
			return nil
		}
		_, _ = fmt.Fprintln(out, "ok")
		return nil
	},
}

type agentClientActionHelp struct {
	Action   string
	Summary  string
	Examples []string
}

func agentClientActionHelpRegistry() []agentClientActionHelp {
	entries := []agentClientActionHelp{
		{Action: "open", Summary: "Navigate to URL", Examples: []string{"roderik agent-client open https://example.com"}},
		{Action: "snapshot", Summary: "Capture ref-aware accessibility snapshot", Examples: []string{"roderik agent-client snapshot -i"}},
		{Action: "click", Summary: "Click selector or @ref", Examples: []string{"roderik agent-client click @e1"}},
		{Action: "fill", Summary: "Fill selector or @ref with text", Examples: []string{"roderik agent-client fill @e2 \"hello\""}},
		{Action: "type", Summary: "Type into selector or @ref", Examples: []string{"roderik agent-client type @e2 \"hello\""}},
		{Action: "press", Summary: "Press key (Enter, Tab, etc.)", Examples: []string{"roderik agent-client press Enter"}},
		{Action: "wait", Summary: "Wait for selector/url/text/load/js/refs condition", Examples: []string{"roderik agent-client wait --refs-valid", "roderik agent-client wait --url \"/dashboard\""}},
		{Action: "get", Summary: "Get page state (url/title)", Examples: []string{"roderik agent-client get title"}},
		{Action: "content", Summary: "Get text/HTML content (alias: get_html)", Examples: []string{"roderik agent-client content"}},
		{Action: "evaluate", Summary: "Run JavaScript (alias: run_js)", Examples: []string{"roderik agent-client evaluate \"(() => document.title)()\""}},
		{Action: "pages", Summary: "List open pages/tabs", Examples: []string{"roderik agent-client pages"}},
		{Action: "use", Summary: "Switch active page/tab", Examples: []string{"roderik agent-client use 1"}},
		{Action: "sync", Summary: "Sync active page with desktop browser state", Examples: []string{"roderik agent-client --desktop sync"}},
		{Action: "close-tab", Summary: "Close active tab", Examples: []string{"roderik agent-client close-tab"}},
		{Action: "close-empty", Summary: "Close empty/about:blank tabs", Examples: []string{"roderik agent-client close-empty"}},
		{Action: "cleanup", Summary: "Best-effort session cleanup", Examples: []string{"roderik agent-client cleanup"}},
		{Action: "bring-to-front", Summary: "Bring active tab to front", Examples: []string{"roderik agent-client bring-to-front"}},
		{Action: "network-list", Summary: "List captured network entries", Examples: []string{"roderik agent-client network-list --type Media --mime audio"}},
		{Action: "network-save", Summary: "Save captured network response by request ID", Examples: []string{"roderik agent-client network-save --request-id req-123"}},
		{Action: "network-set-logging", Summary: "Enable/disable/query network logging", Examples: []string{"roderik agent-client network-set-logging --enabled true"}},
		{Action: "allow-downloads", Summary: "Allow Chrome downloads from the page to a directory (Browser.setDownloadBehavior)", Examples: []string{`roderik agent-client allow-downloads "C:	emp\dl"`}},
		{Action: "duck", Summary: "DuckDuckGo search (client-only)", Examples: []string{"roderik agent-client duck \"golang mcp\""}},
		{Action: "yttrans", Summary: "YouTube transcript download (client-only)", Examples: []string{"roderik agent-client yttrans https://youtu.be/abcdefghijk"}},
		{Action: "ping", Summary: "Check daemon/session health", Examples: []string{"roderik agent-client ping"}},
		{Action: "close", Summary: "Close daemon session/browser", Examples: []string{"roderik agent-client close"}},
		{Action: "find-best", Summary: "Find best element matching a semantic intent", Examples: []string{"roderik agent-client find-best --intent submit_form"}},
		{Action: "act", Summary: "Execute semantic action (find + click/focus)", Examples: []string{"roderik agent-client act --intent accept_cookies"}},
		{Action: "detect-changes", Summary: "Snapshot DOM fingerprint and compare with previous call", Examples: []string{"roderik agent-client detect-changes"}},
		{Action: "fill-form-cdp", Summary: "Fill form fields using trusted CDP Input events", Examples: []string{`roderik agent-client fill-form-cdp --values '{"Email":"a@b.com"}'`}},
		{Action: "scroll-into-view", Summary: "Scroll element into viewport via CDP DOM API", Examples: []string{"roderik agent-client scroll-into-view \"#email\""}},
		{Action: "macro", Summary: "Execute JavaScript macro in goja sandbox with Roderik commands as globals", Examples: []string{`roderik agent-client macro --code "open('https://example.com'); return snapshot();"`}},
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Action < entries[j].Action
	})
	return entries
}

func maybeHandleAgentClientHelp(cmd *cobra.Command, args []string) (bool, error) {
	if len(args) == 0 {
		return false, nil
	}
	if strings.TrimSpace(strings.ToLower(args[0])) != "help" {
		return false, nil
	}
	out := cmd.OutOrStdout()
	registry := agentClientActionHelpRegistry()
	if len(args) == 1 {
		_, _ = fmt.Fprintln(out, "agent-client actions (run: roderik agent-client help <action>):")
		for _, entry := range registry {
			_, _ = fmt.Fprintf(out, "- %s: %s\n", entry.Action, entry.Summary)
		}
		return true, nil
	}
	name := strings.TrimSpace(strings.ToLower(args[1]))
	for _, entry := range registry {
		if entry.Action != name {
			continue
		}
		_, _ = fmt.Fprintf(out, "action: %s\nsummary: %s\n", entry.Action, entry.Summary)
		if len(entry.Examples) > 0 {
			_, _ = fmt.Fprintln(out, "examples:")
			for _, sample := range entry.Examples {
				_, _ = fmt.Fprintf(out, "  %s\n", sample)
			}
		}
		return true, nil
	}
	return true, fmt.Errorf("unknown agent-client action %q", name)
}

func agentClientKnownActions() []string {
	registry := agentClientActionHelpRegistry()
	out := make([]string, 0, len(registry))
	for _, entry := range registry {
		out = append(out, entry.Action)
	}
	return out
}

func runDelegatedAgentClient(cmd *cobra.Command, delegateBase []string, delegateArgs []string, action string) error {
	if action == "cleanup" || action == "close" {
		timeout := delegatedTeardownTimeout()
		ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
		defer cancel()
		err := delegateToWindowsRoderikWithContext(ctx, delegateArgs)
		if err == nil {
			return nil
		}
		if action == "cleanup" && errors.Is(err, context.DeadlineExceeded) {
			fmt.Fprintf(cmd.ErrOrStderr(), "[desktop] delegated cleanup timed out after %s; attempting delegated close fallback\n", timeout)
			closeArgs := append([]string{}, delegateBase...)
			closeArgs = append(closeArgs, "close")
			fallbackCtx, fallbackCancel := context.WithTimeout(cmd.Context(), timeout)
			defer fallbackCancel()
			if closeErr := delegateToWindowsRoderikWithContext(fallbackCtx, closeArgs); closeErr == nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "[desktop] delegated close fallback completed")
				return nil
			} else {
				return fmt.Errorf("delegated cleanup timed out and close fallback failed: %w", closeErr)
			}
		}
		return err
	}
	return delegateToWindowsRoderik(delegateArgs)
}

func isClientOnlyAction(action string) bool {
	switch action {
	case "duck", "yttrans":
		return true
	default:
		return false
	}
}

func runClientOnlyAction(cmd *cobra.Command, parsed client.ParsedCommand) error {
	payload, err := executeClientOnlyAction(parsed.Action, parsed.Params)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if agentClientJSON {
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		return enc.Encode(payload)
	}
	text, _ := payload["text"].(string)
	_, _ = fmt.Fprintln(out, text)
	return nil
}

func executeClientOnlyAction(action string, params map[string]any) (map[string]any, error) {
	switch action {
	case "duck":
		return executeDuckClientOnly(params)
	case "yttrans":
		return executeYTTransClientOnly(params)
	default:
		return nil, fmt.Errorf("unsupported client-only action %q", action)
	}
}

func executeDuckClientOnly(params map[string]any) (map[string]any, error) {
	query, _ := params["query"].(string)
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("duck requires query")
	}
	num := 20
	if raw, ok := params["num"]; ok {
		if parsed := intFromAny(raw); parsed > 0 {
			num = parsed
		}
	}
	result, err := searchDuckForAgentClient(query, num)
	if err != nil {
		if duckclient.IsChallengeError(err) {
			return nil, err
		}
		return nil, fmt.Errorf("duck search failed: %w", err)
	}
	return map[string]any{
		"action": "duck",
		"query":  query,
		"num":    num,
		"text":   result,
	}, nil
}

func executeYTTransClientOnly(params map[string]any) (map[string]any, error) {
	rawURL, _ := params["url"].(string)
	videoURL := strings.TrimSpace(rawURL)
	if videoURL == "" {
		return nil, fmt.Errorf("yttrans requires url")
	}
	language, _ := params["language"].(string)
	language = strings.TrimSpace(language)
	if language == "" {
		language = strings.TrimSpace(ytLanguage)
	}
	if language == "" {
		language = "en"
	}
	outputFolder, _ := params["output_folder"].(string)
	outputFolder = strings.TrimSpace(outputFolder)
	if outputFolder == "" {
		outputFolder = strings.TrimSpace(ytOutputFolder)
	}
	if outputFolder == "" {
		outputFolder = "./yttrans-cache"
	}
	res, err := downloadTranscriptForAgentClient(TranscriptOptions{
		Language:     language,
		URL:          videoURL,
		OutputFolder: outputFolder,
	})
	if err != nil {
		return nil, err
	}
	text := fmt.Sprintf("Transcript saved to %s (video=%s, language=%s).\n\n%s", res.TextPath, res.VideoID, res.Language, res.Text)
	return map[string]any{
		"action":        "yttrans",
		"url":           videoURL,
		"language":      res.Language,
		"output_folder": outputFolder,
		"video_id":      res.VideoID,
		"text_path":     res.TextPath,
		"text":          text,
	}, nil
}

func shouldRunDelegatedPreflight(action string) bool {
	switch action {
	case "ping", "close", "cleanup":
		return false
	default:
		return true
	}
}

func warnIfRefsInvalid(dst io.Writer, resp protocol.Response) {
	if resp.Success == nil || !*resp.Success || len(resp.Data) == 0 || dst == nil {
		return
	}
	var payload map[string]any
	if err := json.Unmarshal(resp.Data, &payload); err != nil {
		return
	}
	raw, ok := payload["refs_valid"]
	if !ok {
		return
	}
	refsValid, ok := raw.(bool)
	if !ok || refsValid {
		return
	}
	fmt.Fprintln(dst, "[agent] refs are invalid; run `snapshot` to refresh refs")
}

type versionWarning struct {
	Message        string `json:"message"`
	ClientVersion  string `json:"client_version"`
	DaemonVersion  string `json:"daemon_version"`
	ClientProtocol int    `json:"client_protocol"`
	DaemonProtocol int    `json:"daemon_protocol"`
}

func checkVersion(ctx context.Context, cfg client.Config) *versionWarning {
	req := protocol.Request{
		Version: protocol.Version,
		ID:      fmt.Sprintf("v%d", time.Now().UnixNano()),
		Action:  "ping",
	}
	resp, err := client.Send(ctx, cfg, req)
	if err != nil || resp.Success == nil || !*resp.Success || len(resp.Data) == 0 {
		return nil
	}
	var payload map[string]any
	if err := json.Unmarshal(resp.Data, &payload); err != nil {
		return nil
	}
	daemonProtocol := intFromAny(payload["protocol_version"])
	daemonVersion := stringFromAny(payload["build_version"])
	clientVersion := buildinfo.Version()

	if daemonProtocol == 0 && daemonVersion == "" {
		return nil
	}
	if daemonProtocol == protocol.Version && daemonVersion == clientVersion {
		return nil
	}
	message := fmt.Sprintf("daemon version mismatch (daemon=%s protocol=%d, client=%s protocol=%d)",
		daemonVersion, daemonProtocol, clientVersion, protocol.Version)
	return &versionWarning{
		Message:        message,
		ClientVersion:  clientVersion,
		DaemonVersion:  daemonVersion,
		ClientProtocol: protocol.Version,
		DaemonProtocol: daemonProtocol,
	}
}

func encodeJSONWithWarning(out io.Writer, resp protocol.Response, warning *versionWarning) error {
	payload := map[string]any{
		"response": resp,
	}
	if warning != nil {
		payload["warning"] = warning
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	return enc.Encode(payload)
}

func intFromAny(v any) int {
	switch typed := v.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	case json.Number:
		i, _ := typed.Int64()
		return int(i)
	default:
		return 0
	}
}

func stringFromAny(v any) string {
	switch typed := v.(type) {
	case string:
		return typed
	default:
		return ""
	}
}

func init() {
	agentClientCmd.Flags().StringVar(&agentClientSession, "session", daemon.DefaultSession(), "Session name (used for daemon socket/process identity)")
	agentClientCmd.Flags().StringVar(&agentClientDaemonPath, "daemon", "", "Path to daemon binary")
	agentClientCmd.Flags().BoolVar(&agentClientJSON, "json", false, "Print structured JSON response")
	agentClientCmd.Flags().BoolVar(&agentClientDebug, "debug", false, "Enable debug output")
	agentClientCmd.Flags().BoolVar(&agentClientDesktop, "desktop", false, "Autostart daemon in Windows desktop mode (WSL defaults to Windows roderik.exe delegation; set RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1 to opt out)")
	agentClientCmd.Flags().StringVar(&agentClientProfile, "profile", "", "Windows Chrome profile directory to use")
	agentClientCmd.Flags().StringVar(&agentClientProfileTitle, "profile-title", "", "Override the profile window title")
	agentClientCmd.Flags().SetInterspersed(false)
	RootCmd.AddCommand(agentClientCmd)
}

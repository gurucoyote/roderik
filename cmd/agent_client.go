package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	Short: "Send a single agent command to the daemon",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		parsed, err := client.ParseCommand(args)
		if err != nil {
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
	agentClientCmd.Flags().StringVar(&agentClientSession, "session", daemon.DefaultSession(), "Session name")
	agentClientCmd.Flags().StringVar(&agentClientDaemonPath, "daemon", "", "Path to daemon binary")
	agentClientCmd.Flags().BoolVar(&agentClientJSON, "json", false, "Print raw JSON response")
	agentClientCmd.Flags().BoolVar(&agentClientDebug, "debug", false, "Enable debug output")
	agentClientCmd.Flags().BoolVar(&agentClientDesktop, "desktop", false, "Autostart daemon in Windows desktop mode (WSL defaults to Windows roderik.exe delegation; set RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1 to opt out)")
	agentClientCmd.Flags().StringVar(&agentClientProfile, "profile", "", "Windows Chrome profile directory to use")
	agentClientCmd.Flags().StringVar(&agentClientProfileTitle, "profile-title", "", "Override the profile window title")
	agentClientCmd.Flags().SetInterspersed(false)
	RootCmd.AddCommand(agentClientCmd)
}

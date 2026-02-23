package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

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

var agentClientCmd = &cobra.Command{
	Use:   "agent-client <command> [args...]",
	Short: "Send a single agent command to the daemon",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		parsed, err := client.ParseCommand(args)
		if err != nil {
			return err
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
	agentClientCmd.Flags().BoolVar(&agentClientDesktop, "desktop", false, "Autostart daemon in Windows desktop mode")
	agentClientCmd.Flags().StringVar(&agentClientProfile, "profile", "", "Windows Chrome profile directory to use")
	agentClientCmd.Flags().StringVar(&agentClientProfileTitle, "profile-title", "", "Override the profile window title")
	agentClientCmd.Flags().SetInterspersed(false)
	RootCmd.AddCommand(agentClientCmd)
}

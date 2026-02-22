package cmd

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"roderik/internal/agent/client"
	"roderik/internal/agent/daemon"
	"roderik/internal/agent/protocol"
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

		resp, err := client.Send(cmd.Context(), client.Config{
			Session:      agentClientSession,
			DaemonPath:   agentClientDaemonPath,
			Debug:        agentClientDebug,
			Desktop:      agentClientDesktop,
			Profile:      agentClientProfile,
			ProfileTitle: agentClientProfileTitle,
		}, req)
		if err != nil {
			return err
		}

		out := cmd.OutOrStdout()
		if agentClientJSON {
			return protocol.EncodeResponse(out, resp)
		}

		if resp.Success == nil || !*resp.Success {
			return fmt.Errorf("%s", resp.Error)
		}
		if len(resp.Data) > 0 {
			_, _ = fmt.Fprintln(out, string(resp.Data))
			return nil
		}
		_, _ = fmt.Fprintln(out, "ok")
		return nil
	},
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

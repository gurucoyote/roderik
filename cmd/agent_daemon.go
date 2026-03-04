package cmd

import (
	"context"

	"github.com/spf13/cobra"

	"roderik/internal/agent/daemon"
)

var agentDaemonSession string
var agentDaemonDesktop bool
var agentDaemonProfile string
var agentDaemonProfileTitle string
var agentDaemonLogFile string

var agentDaemonCmd = &cobra.Command{
	Use:   "agent-daemon",
	Short: "Start the agent daemon",
	Long: `Start a long-lived daemon that hosts browser sessions for agent-client or MCP.

Most users can skip manual startup because agent-client auto-starts the daemon on demand.
Run it directly when you want explicit lifecycle control or dedicated logging.`,
	Example: `  # Start default headless daemon session
  roderik agent-daemon

  # Start named session
  roderik agent-daemon --session smoke

  # Start desktop-attached daemon (WSL delegates to Windows roderik.exe by default)
  roderik agent-daemon --desktop --session win --profile "Roderik"`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if agentDaemonDesktop && shouldDelegateDesktopToWindows() {
			delegateArgs := []string{"agent-daemon", "--desktop", "--session", agentDaemonSession}
			if agentDaemonProfile != "" {
				delegateArgs = append(delegateArgs, "--profile", agentDaemonProfile)
			}
			if agentDaemonProfileTitle != "" {
				delegateArgs = append(delegateArgs, "--profile-title", agentDaemonProfileTitle)
			}
			if agentDaemonLogFile != "" {
				delegateArgs = append(delegateArgs, "--log-file", agentDaemonLogFile)
			}
			return delegateToWindowsRoderik(delegateArgs)
		}

		ctx := context.Background()
		return daemon.Run(ctx, daemon.Config{
			Session:      agentDaemonSession,
			Desktop:      agentDaemonDesktop,
			Profile:      agentDaemonProfile,
			ProfileTitle: agentDaemonProfileTitle,
			LogFile:      agentDaemonLogFile,
		})
	},
}

func init() {
	agentDaemonCmd.Flags().StringVar(&agentDaemonSession, "session", daemon.DefaultSession(), "Session name")
	agentDaemonCmd.Flags().BoolVar(&agentDaemonDesktop, "desktop", false, "Attach to Windows desktop Chrome (WSL defaults to Windows roderik.exe delegation; set RODERIK_DESKTOP_NO_WINDOWS_DELEGATE=1 to opt out)")
	agentDaemonCmd.Flags().StringVar(&agentDaemonProfile, "profile", "", "Windows Chrome profile directory to use")
	agentDaemonCmd.Flags().StringVar(&agentDaemonProfileTitle, "profile-title", "", "Override the profile window title")
	agentDaemonCmd.Flags().StringVar(&agentDaemonLogFile, "log-file", "", "Append daemon logs to the specified file")
	RootCmd.AddCommand(agentDaemonCmd)
}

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

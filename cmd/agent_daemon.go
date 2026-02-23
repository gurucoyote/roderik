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
	agentDaemonCmd.Flags().BoolVar(&agentDaemonDesktop, "desktop", false, "Attach to Windows desktop Chrome")
	agentDaemonCmd.Flags().StringVar(&agentDaemonProfile, "profile", "", "Windows Chrome profile directory to use")
	agentDaemonCmd.Flags().StringVar(&agentDaemonProfileTitle, "profile-title", "", "Override the profile window title")
	agentDaemonCmd.Flags().StringVar(&agentDaemonLogFile, "log-file", "", "Append daemon logs to the specified file")
	RootCmd.AddCommand(agentDaemonCmd)
}

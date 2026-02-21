package cmd

import (
	"context"

	"github.com/spf13/cobra"

	"roderik/internal/agent/daemon"
)

var agentDaemonSession string

var agentDaemonCmd = &cobra.Command{
	Use:   "agent-daemon",
	Short: "Start the agent daemon",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		return daemon.Run(ctx, daemon.Config{Session: agentDaemonSession})
	},
}

func init() {
	agentDaemonCmd.Flags().StringVar(&agentDaemonSession, "session", daemon.DefaultSession(), "Session name")
	RootCmd.AddCommand(agentDaemonCmd)
}

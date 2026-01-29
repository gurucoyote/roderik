package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var SetCmd = &cobra.Command{
	Use:   "set",
	Short: "Set or toggle the value of a command-line flag",
	Args:  cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := replSet(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

func init() {
}

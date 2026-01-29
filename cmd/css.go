package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var ComputedStyleCmd = &cobra.Command{
	Use:   "computedstyles",
	Short: "Output the computed styles of the currently selected element in a format suitable for a .css file",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replComputedStyles(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

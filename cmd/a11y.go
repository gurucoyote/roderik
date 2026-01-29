package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var OutputJson bool
var quaxCmd = &cobra.Command{
	Use:   "quax",
	Short: "Query the accessibility tree of the current element",
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) > 1 {
			fmt.Println("Error: quax takes at most one url argument")
			return
		}
		url := ""
		if len(args) == 1 {
			url = args[0]
		}
		if err := runQuax(url, OutputJson); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var markdownCmd = &cobra.Command{
	Use:   "to_markdown",
	Short: "Convert the current element or page into a Markdown document",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replMarkdown(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

func init() {
	quaxCmd.Flags().BoolVarP(&OutputJson, "json", "j", false, "Output JSON format")
}

var pickCmd = &cobra.Command{
	Use:     "pick",
	Aliases: []string{"id", "pickid"},
	Short:   "Pick a node by its id",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replPick(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

func init() {
	RootCmd.AddCommand(quaxCmd)
	RootCmd.AddCommand(markdownCmd)
}

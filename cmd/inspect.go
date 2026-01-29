package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var BoxCmd = &cobra.Command{
	Use:   "box",
	Short: "Get the box of the current element",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replBox(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var TextCmd = &cobra.Command{
	Use:   "text [length]",
	Short: "Print the text of the current element",
	Args:  cobra.MaximumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := replText(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var HtmlCmd = &cobra.Command{
	Use:   "html",
	Short: "Print the HTML of the current element",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replHTML(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

func init() {
	RootCmd.AddCommand(HtmlCmd)
}

var DescribeCmd = &cobra.Command{
	Use:   "describe",
	Short: "Describe the current element as a JSON string",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replDescribe(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var XPathCmd = &cobra.Command{
	Use:   "xpath",
	Short: "Get the optimized xpath of the current element",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replXPath(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

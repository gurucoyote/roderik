package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
	"roderik/internal/browserdriver"
)

func hasCurrentElement() bool {
	if CurrentElement == nil {
		fmt.Println("Error: CurrentElement is not defined. Please load a page or navigate to an element first.")
		return false
	}
	return true
}

var ElemCmd = &cobra.Command{
	Use:   "elem [selector]",
	Short: "Navigate to the first element that matches the CSS selector",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := replElem(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var BodyCmd = &cobra.Command{
	Use:   "body",
	Short: "Navigate to the document's body",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replBody(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var HeadCmd = &cobra.Command{
	Use:   "head [level]",
	Short: "Navigate to the first heading of the specified level, or any level if none is specified",
	Args:  cobra.MaximumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := replHead(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var elementList []*browserdriver.Element
var currentIndex int

var SearchCmd = &cobra.Command{
	Use:   "search [selector]",
	Short: "Search for elements matching the CSS selector and build an internal list",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := replSearch(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var FindCmd = &cobra.Command{
	Use:   "find [substring]",
	Short: "Find elements whose own direct text nodes contain the provided substring",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := replFind(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var FirstCmd = &cobra.Command{
	Use:   "first",
	Short: "Navigate to the first element in the list",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replFirst(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var LastCmd = &cobra.Command{
	Use:   "last",
	Short: "Navigate to the last element in the list",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replLast(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var NextCmd = &cobra.Command{
	Use:   "next",
	Short: "Navigate to the next element in the list",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replNext(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var NsCmd = &cobra.Command{
	Use:   "ns",
	Short: "Navigate to the next sibling element",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replNs(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}
var PrevCmd = &cobra.Command{
	Use:   "prev",
	Short: "Navigate to the previous element in the list",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replPrev(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}
var PsCmd = &cobra.Command{
	Use:   "ps",
	Short: "Navigate to the previous sibling element",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replPs(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var WalkCmd = &cobra.Command{
	Use:   "walk",
	Short: "Walk to the next element for a number of steps",
	Run: func(cmd *cobra.Command, args []string) {
		steps, _ := cmd.Flags().GetInt("steps")
		stepArgs := []string{strconv.Itoa(steps)}
		if err := replWalk(stepArgs); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

func init() {
	WalkCmd.Flags().Int("steps", 4, "Number of steps to walk")
}

var ChildCmd = &cobra.Command{
	Use:   "child",
	Short: "Navigate to the first child of the current element",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replChild(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var ParentCmd = &cobra.Command{
	Use:   "parent",
	Short: "Navigate to the parent of the current element",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replParent(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

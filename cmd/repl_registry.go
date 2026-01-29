package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

type replCommand struct {
	needsPage bool
	run       func(args []string) error
}

var replRegistry = map[string]replCommand{
	// interactive navigation
	"elem":   {needsPage: true, run: replRunCobra(ElemCmd)},
	"body":   {needsPage: true, run: replRunCobra(BodyCmd)},
	"head":   {needsPage: true, run: replRunCobra(HeadCmd)},
	"search": {needsPage: true, run: replRunCobra(SearchCmd)},
	"find":   {needsPage: true, run: replRunCobra(FindCmd)},
	"first":  {needsPage: true, run: replRunCobra(FirstCmd)},
	"last":   {needsPage: true, run: replRunCobra(LastCmd)},
	"next":   {needsPage: true, run: replRunCobra(NextCmd)},
	"ns":     {needsPage: true, run: replRunCobra(NsCmd)},
	"prev":   {needsPage: true, run: replRunCobra(PrevCmd)},
	"ps":     {needsPage: true, run: replRunCobra(PsCmd)},
	"walk":   {needsPage: true, run: replRunCobra(WalkCmd)},
	"child":  {needsPage: true, run: replRunCobra(ChildCmd)},
	"parent": {needsPage: true, run: replRunCobra(ParentCmd)},

	// element interaction
	"click":  {needsPage: true, run: replRunCobra(ClickCmd)},
	"rclick": {needsPage: true, run: replRunCobra(RClickCmd)},
	"type":   {needsPage: true, run: replRunCobra(TypeCmd)},

	// inspection
	"box":            {needsPage: true, run: replRunCobra(BoxCmd)},
	"text":           {needsPage: true, run: replRunCobra(TextCmd)},
	"html":           {needsPage: true, run: replRunCobra(HtmlCmd)},
	"describe":       {needsPage: true, run: replRunCobra(DescribeCmd)},
	"xpath":          {needsPage: true, run: replRunCobra(XPathCmd)},
	"computedstyles": {needsPage: true, run: replRunCobra(ComputedStyleCmd)},
	"computed-style": {needsPage: true, run: replRunCobra(ComputedStyleCmd)},

	// a11y helpers
	"quax":        {needsPage: true, run: replRunCobra(quaxCmd)},
	"pick":        {needsPage: true, run: replRunCobra(pickCmd)},
	"markdown":    {needsPage: true, run: replRunCobra(markdownCmd)},
	"to_markdown": {needsPage: true, run: replRunCobra(markdownCmd)},

	// ai chat
	"ai":   {needsPage: true, run: replRunCobra(aiCmd)},
	"chat": {needsPage: true, run: replRunCobra(aiCmd)},

	// session helpers
	"reload": {needsPage: true, run: replRunCobra(ReloadCmd)},
	"set":    {needsPage: false, run: replRunCobra(SetCmd)},
	"clear":  {needsPage: false, run: replRunCobra(ClearCmd)},
	"cls":    {needsPage: false, run: replRunCobra(ClearCmd)},
	"exit":   {needsPage: false, run: replRunCobra(ExitCmd)},
	"q":      {needsPage: false, run: replRunCobra(ExitCmd)},
	"bye":    {needsPage: false, run: replRunCobra(ExitCmd)},
}

func replCommandFor(name string) (replCommand, bool) {
	command, ok := replRegistry[name]
	return command, ok
}

func withReplRegistry(fn func(map[string]replCommand)) {
	original := replRegistry
	defer func() {
		replRegistry = original
	}()
	fn(replRegistry)
}

func replRunCobra(cmd *cobra.Command) func(args []string) error {
	return func(args []string) error {
		if cmd == nil {
			return fmt.Errorf("command not available")
		}
		if flags := cmd.Flags(); flags != nil {
			if err := flags.Parse(args); err != nil {
				return err
			}
			args = flags.Args()
		}
		if cmd.Args != nil {
			if err := cmd.Args(cmd, args); err != nil {
				return err
			}
		}
		if cmd.RunE != nil {
			return cmd.RunE(cmd, args)
		}
		if cmd.Run != nil {
			cmd.Run(cmd, args)
		}
		return nil
	}
}

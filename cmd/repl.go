package cmd

import (
	"strings"

	"github.com/chzyer/readline"
	"github.com/go-rod/rod"
)

func RunREPL() error {
	if err := initLogging(); err != nil {
		return err
	}
	prepareBrowserBackup := prepareBrowserFunc
	prepareBrowserFunc = replPrepareBrowserFunc
	defer func() {
		prepareBrowserFunc = prepareBrowserBackup
	}()
	rl, err := readline.New("> ")
	if err != nil {
		return err
	}
	defer rl.Close()
	defer cleanupTempUserData()

	for {
		input, err := rl.Readline()
		if err != nil {
			return err
		}
		LogUserInput(input)
		args := strings.Fields(input)
		if err := executeREPLCommand(args); err != nil {
			_, _ = rl.Write([]byte(err.Error() + "\n"))
		}
	}
}

func executeREPLCommand(args []string) error {
	if len(args) == 0 {
		return nil
	}
	name := strings.ToLower(args[0])
	if replNeedsPage(name) {
		_, err := withPage(func() (struct{}, error) {
			return struct{}{}, executeREPLCobra(args)
		})
		return err
	}
	return executeREPLCobra(args)
}

var replPrepareBrowserFunc = func() (*rod.Browser, error) {
	return prepareBrowserFunc()
}

func executeREPLCobra(args []string) error {
	origPre := RootCmd.PersistentPreRun
	origPost := RootCmd.PersistentPostRun
	RootCmd.PersistentPreRun = nil
	RootCmd.PersistentPostRun = nil
	defer func() {
		RootCmd.PersistentPreRun = origPre
		RootCmd.PersistentPostRun = origPost
	}()
	RootCmd.SetArgs(args)
	return RootCmd.Execute()
}

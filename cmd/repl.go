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
	if len(args) == 1 && (args[0] == "exit" || args[0] == "q" || args[0] == "Q" || args[0] == "bye") {
		cleanupTempUserData()
		return nil
	}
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

var replPrepareBrowserFunc = func() (*rod.Browser, error) {
	return prepareBrowserFunc()
}

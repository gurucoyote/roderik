package cmd

import (
	"fmt"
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
	command, ok := replCommandFor(name)
	if !ok {
		return fmt.Errorf("unknown command: %s", name)
	}
	if command.needsPage {
		return replWithPage(func() error {
			return command.run(args[1:])
		})
	}
	return command.run(args[1:])
}

var replPrepareBrowserFunc = func() (*rod.Browser, error) {
	return prepareBrowserFunc()
}

var replWithPage = func(fn func() error) error {
	_, err := withPage(func() (struct{}, error) {
		return struct{}{}, fn()
	})
	return err
}

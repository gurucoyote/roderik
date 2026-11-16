package cmd

import (
	"fmt"
	"strings"

	"github.com/chzyer/readline"
	"roderik/internal/browserdriver"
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
	if command.run == nil && (name == "help" || name == "?") {
		command.run = replHelp
	}
	if command.needsPage {
		return replWithPage(func() error {
			if err := command.run(args[1:]); err != nil {
				return replWrapUsageError(name, command, err)
			}
			return nil
		})
	}
	if err := command.run(args[1:]); err != nil {
		return replWrapUsageError(name, command, err)
	}
	return nil
}

var replPrepareBrowserFunc = func() (*browserdriver.Browser, error) {
	return prepareBrowserFunc()
}

var replWithPage = func(fn func() error) error {
	_, err := withPage(func() (struct{}, error) {
		return struct{}{}, fn()
	})
	return err
}

func replWrapUsageError(name string, cmd replCommand, err error) error {
	if err == nil {
		return nil
	}
	if cmd.usage == "" {
		return err
	}
	return fmt.Errorf("%s\nusage: %s", err.Error(), cmd.usage)
}

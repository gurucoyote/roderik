package cmd

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestREPLRegistryDispatchNoPage(t *testing.T) {
	withReplRegistry(func(reg map[string]replCommand) {
		ran := false
		reg["nopage"] = replCommand{
			needsPage: false,
			run: func(args []string) error {
				ran = true
				if len(args) != 2 || args[0] != "a" || args[1] != "b" {
					t.Fatalf("unexpected args: %#v", args)
				}
				return nil
			},
		}

		if err := executeREPLCommand([]string{"nopage", "a", "b"}); err != nil {
			t.Fatalf("executeREPLCommand returned error: %v", err)
		}
		if !ran {
			t.Fatal("expected nopage handler to run")
		}
	})
}

func TestREPLRegistryDispatchNeedsPage(t *testing.T) {
	withReplRegistry(func(reg map[string]replCommand) {
		ran := false
		reg["pagecmd"] = replCommand{
			needsPage: true,
			run: func(args []string) error {
				ran = true
				if len(args) != 1 || args[0] != "ok" {
					t.Fatalf("unexpected args: %#v", args)
				}
				return nil
			},
		}

		origWithPage := replWithPage
		defer func() {
			replWithPage = origWithPage
		}()
		var withPageCalled bool
		replWithPage = func(fn func() error) error {
			withPageCalled = true
			return fn()
		}

		if err := executeREPLCommand([]string{"pagecmd", "ok"}); err != nil {
			t.Fatalf("executeREPLCommand returned error: %v", err)
		}
		if !withPageCalled {
			t.Fatal("expected withPage to be called")
		}
		if !ran {
			t.Fatal("expected pagecmd handler to run")
		}
	})
}

func TestREPLRegistryUnknownCommand(t *testing.T) {
	withReplRegistry(func(reg map[string]replCommand) {
		delete(reg, "missing")
		if err := executeREPLCommand([]string{"missing"}); err == nil {
			t.Fatal("expected error for unknown command")
		}
	})
}

func TestREPLRegistryHelpOutput(t *testing.T) {
	withReplRegistry(func(reg map[string]replCommand) {
		reg["help"] = replCommand{needsPage: false, run: replHelp, usage: "help", short: "Show REPL help"}
		reg["elem"] = replCommand{needsPage: true, run: replElem, usage: "elem <selector>", short: "Navigate to the first element that matches the CSS selector"}
		reg["noop"] = replCommand{needsPage: false, run: func(args []string) error { return nil }, usage: "noop", short: "noop cmd"}

		origStdout := os.Stdout
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("pipe setup failed: %v", err)
		}
		os.Stdout = w
		defer func() {
			os.Stdout = origStdout
		}()

		if err := executeREPLCommand([]string{"help"}); err != nil {
			_ = w.Close()
			_ = r.Close()
			t.Fatalf("executeREPLCommand returned error: %v", err)
		}
		_ = w.Close()
		output, _ := io.ReadAll(r)
		_ = r.Close()
		text := string(output)
		if !strings.Contains(text, "REPL commands:") {
			t.Fatalf("expected help header, got: %s", text)
		}
		if !strings.Contains(text, "elem") || !strings.Contains(text, "help") {
			t.Fatalf("expected help output to include commands, got: %s", text)
		}
		if !strings.Contains(text, "usage: elem <selector>") || !strings.Contains(text, "Navigate to the first element") {
			t.Fatalf("expected help output to include usage and short description, got: %s", text)
		}
	})
}

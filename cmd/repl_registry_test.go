package cmd

import "testing"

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

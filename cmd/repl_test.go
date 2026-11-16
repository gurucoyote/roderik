package cmd

import (
	"testing"

	"github.com/headlesslab/wand"
)

func TestREPLLazyInitSkipsStartup(t *testing.T) {
	origPrepare := prepareBrowserFunc
	defer func() { prepareBrowserFunc = origPrepare }()

	called := false
	prepareBrowserFunc = func() (*wand.Browser, error) {
		called = true
		return wand.New(), nil
	}

	replPrepareBrowserFunc = func() (*wand.Browser, error) {
		called = true
		return wand.New(), nil
	}

	if err := executeREPLCommand([]string{}); err != nil {
		t.Fatalf("executeREPLCommand returned error: %v", err)
	}
	if called {
		t.Fatalf("expected no browser init during REPL startup")
	}
}

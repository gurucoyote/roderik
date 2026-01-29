package cmd

import (
	"testing"

	"github.com/go-rod/rod"
)

func TestREPLLazyInitSkipsStartup(t *testing.T) {
	origPrepare := prepareBrowserFunc
	defer func() { prepareBrowserFunc = origPrepare }()

	called := false
	prepareBrowserFunc = func() (*rod.Browser, error) {
		called = true
		return rod.New(), nil
	}

	replPrepareBrowserFunc = func() (*rod.Browser, error) {
		called = true
		return rod.New(), nil
	}

	if err := executeREPLCommand([]string{}); err != nil {
		t.Fatalf("executeREPLCommand returned error: %v", err)
	}
	if called {
		t.Fatalf("expected no browser init during REPL startup")
	}
}

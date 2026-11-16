package cmd

import (
	"testing"

	"github.com/headlesslab/wand"
)

func TestDesktopLazyInitSkipsStartupForMCP(t *testing.T) {
	desktopConnectorBackup := desktopConnector
	prepareBrowserBackup := prepareBrowserFunc
	defer func() {
		desktopConnector = desktopConnectorBackup
		prepareBrowserFunc = prepareBrowserBackup
	}()

	Browser = nil
	Page = nil
	CurrentElement = nil
	Desktop = true

	RootCmd.PersistentPreRun(mcpCmd, nil)
	if Browser != nil || Page != nil {
		t.Fatalf("expected browser/page to remain nil until first MCP action when --desktop is used")
	}

	called := false
	desktopConnector = func(func(string, ...interface{})) (string, string, error) {
		called = true
		Browser = wand.New()
		Page = &wand.Page{}
		return "ws://fake", "localhost", nil
	}

	_, err := withPage(func() (string, error) {
		return "ok", nil
	})
	if err != nil {
		t.Fatalf("withPage returned error: %v", err)
	}
	if !called {
		t.Fatalf("expected desktop connector to be invoked lazily on first MCP access")
	}
}

func TestNonDesktopLazyInitSkipsStartupForMCP(t *testing.T) {
	desktopConnectorBackup := desktopConnector
	prepareBrowserBackup := prepareBrowserFunc
	defer func() {
		desktopConnector = desktopConnectorBackup
		prepareBrowserFunc = prepareBrowserBackup
	}()

	Browser = nil
	Page = nil
	CurrentElement = nil
	Desktop = false

	called := false
	prepareBrowserFunc = func() (*wand.Browser, error) {
		called = true
		return wand.New(), nil
	}
	newPageForBrowserBackup := newPageForBrowser
	defer func() { newPageForBrowser = newPageForBrowserBackup }()
	newPageForBrowser = func(_ *wand.Browser) (*wand.Page, error) {
		return &wand.Page{}, nil
	}

	RootCmd.PersistentPreRun(mcpCmd, nil)
	if called {
		t.Fatalf("expected headless browser to remain uninitialized during MCP startup")
	}

	_, err := withPage(func() (string, error) {
		return "ok", nil
	})
	if err != nil {
		t.Fatalf("withPage returned error: %v", err)
	}
	if !called {
		t.Fatalf("expected browser to initialize on first MCP access")
	}
}

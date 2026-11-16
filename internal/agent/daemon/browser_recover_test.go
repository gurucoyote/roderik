package daemon

import (
	"context"
	"errors"
	"testing"

	"github.com/headlesslab/wand"
	"roderik/internal/desktop"
)

func TestEnsureBrowserDesktopReattachesAfterStaleBrowser(t *testing.T) {
	prevVersion := daemonBrowserVersion
	prevAttach := daemonAttachDesktop
	t.Cleanup(func() {
		daemonBrowserVersion = prevVersion
		daemonAttachDesktop = prevAttach
	})

	stale := &wand.Browser{}
	fresh := &wand.Browser{}
	session := NewSession()
	session.Browser = stale

	versionCalls := 0
	daemonBrowserVersion = func(browser *wand.Browser) error {
		versionCalls++
		if browser != stale {
			t.Fatalf("unexpected browser version check for %#v", browser)
		}
		return errors.New("stale browser")
	}
	attachCalls := 0
	daemonAttachDesktop = func(ctx context.Context, cfg desktop.AttachConfig) (desktop.AttachResult, error) {
		attachCalls++
		return desktop.AttachResult{Browser: fresh}, nil
	}

	got, err := ensureBrowser(context.Background(), session, Config{Desktop: true, Session: "test"})
	if err != nil {
		t.Fatalf("ensureBrowser returned error: %v", err)
	}
	if got != fresh {
		t.Fatalf("expected fresh browser, got %#v", got)
	}
	if session.Browser != fresh {
		t.Fatalf("expected session browser to be replaced")
	}
	if versionCalls != 1 {
		t.Fatalf("expected 1 version check, got %d", versionCalls)
	}
	if attachCalls != 1 {
		t.Fatalf("expected 1 desktop attach, got %d", attachCalls)
	}
}

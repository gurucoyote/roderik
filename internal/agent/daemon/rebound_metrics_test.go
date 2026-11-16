package daemon

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/headlesslab/wand"
	"roderik/internal/agent/protocol"
	"roderik/internal/agent/snapshot"
)

// brokenContext is the driver error a dead CDP execution context produces. The
// rebound path exists for exactly this case.
var brokenContext = errors.New("Inspected target navigated or closed")

func TestReboundDesktopPageCountsAttemptAndSuccess(t *testing.T) {
	prevEnsurePage := daemonEnsurePage
	t.Cleanup(func() { daemonEnsurePage = prevEnsurePage })

	calls := 0
	daemonEnsurePage = func(ctx context.Context, session *Session, cfg Config) (*wand.Page, error) {
		calls++
		if calls == 1 {
			return nil, brokenContext
		}
		return &wand.Page{}, nil
	}

	session := NewSession()

	if _, err := reboundDesktopPage(context.Background(), session, Config{Desktop: true}); !errors.Is(err, brokenContext) {
		t.Fatalf("first rebound: want the broken-context error, got %v", err)
	}
	if _, err := reboundDesktopPage(context.Background(), session, Config{Desktop: true}); err != nil {
		t.Fatalf("second rebound: want a fresh page, got %v", err)
	}

	attempts, successes := session.reboundTotals()
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if successes != 1 {
		t.Fatalf("successes = %d, want 1", successes)
	}
}

func TestHandleSnapshotDesktopCountsRebound(t *testing.T) {
	prevEnsurePage := daemonEnsurePage
	prevRunSnapshot := daemonRunSnapshot
	prevSnapshotPage := daemonSnapshotPage
	t.Cleanup(func() {
		daemonEnsurePage = prevEnsurePage
		daemonRunSnapshot = prevRunSnapshot
		daemonSnapshotPage = prevSnapshotPage
	})

	daemonEnsurePage = func(ctx context.Context, session *Session, cfg Config) (*wand.Page, error) {
		return &wand.Page{}, nil
	}
	daemonSnapshotPage = func(page *wand.Page) *wand.Page { return page }

	snapshotCalls := 0
	daemonRunSnapshot = func(page *wand.Page, opts snapshot.Options) (snapshot.Result, error) {
		snapshotCalls++
		if snapshotCalls == 1 {
			return snapshot.Result{}, brokenContext
		}
		return snapshot.Result{
			Text: "ok",
			Refs: snapshot.RefMap{"@e1": {Name: "ok", Role: "heading"}},
		}, nil
	}

	session := NewSession()
	req := protocol.Request{Version: protocol.Version, ID: "reb1", Action: "snapshot"}
	resp := handleSnapshot(context.Background(), req, session, Config{Desktop: true})
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected the second attempt to succeed, got %#v", resp)
	}

	attempts, successes := session.reboundTotals()
	if attempts != 1 || successes != 1 {
		t.Fatalf("rebound totals = %d/%d, want 1/1", attempts, successes)
	}
}

func TestRequestEndLogCarriesReboundCounter(t *testing.T) {
	prevEnsurePage := daemonEnsurePage
	prevRunSnapshot := daemonRunSnapshot
	prevSnapshotPage := daemonSnapshotPage
	t.Cleanup(func() {
		daemonEnsurePage = prevEnsurePage
		daemonRunSnapshot = prevRunSnapshot
		daemonSnapshotPage = prevSnapshotPage
	})

	daemonEnsurePage = func(ctx context.Context, session *Session, cfg Config) (*wand.Page, error) {
		return &wand.Page{}, nil
	}
	daemonSnapshotPage = func(page *wand.Page) *wand.Page { return page }

	snapshotCalls := 0
	daemonRunSnapshot = func(page *wand.Page, opts snapshot.Options) (snapshot.Result, error) {
		snapshotCalls++
		if snapshotCalls == 1 {
			return snapshot.Result{}, brokenContext
		}
		return snapshot.Result{Text: "ok"}, nil
	}

	var buf bytes.Buffer
	prevOut := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prevOut) })

	session := NewSession()
	req := protocol.Request{Version: protocol.Version, ID: "reb2", Action: "snapshot"}
	DispatchRequest(context.Background(), session, Config{Desktop: true}, req)

	var endLine string
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.Contains(line, "request end") && strings.Contains(line, "reb2") {
			endLine = line
		}
	}
	if endLine == "" {
		t.Fatalf("no request end line for reb2 in log:\n%s", buf.String())
	}
	for _, want := range []string{`action="snapshot"`, "ok=true", "dur=", "rebound=1/1"} {
		if !strings.Contains(endLine, want) {
			t.Fatalf("request end line %q does not carry %q", endLine, want)
		}
	}
}

func TestRequestEndLogCarriesZeroReboundCounter(t *testing.T) {
	prevEnsurePage := daemonEnsurePage
	t.Cleanup(func() { daemonEnsurePage = prevEnsurePage })

	daemonEnsurePage = func(ctx context.Context, session *Session, cfg Config) (*wand.Page, error) {
		return &wand.Page{}, nil
	}

	var buf bytes.Buffer
	prevOut := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prevOut) })

	session := NewSession()
	req := protocol.Request{Version: protocol.Version, ID: "reb3", Action: "ping"}
	DispatchRequest(context.Background(), session, Config{}, req)

	var endLine string
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.Contains(line, "request end") && strings.Contains(line, "reb3") {
			endLine = line
		}
	}
	if endLine == "" {
		t.Fatalf("no request end line for reb3 in log:\n%s", buf.String())
	}
	if !strings.Contains(endLine, "rebound=0/0") {
		t.Fatalf("request end line %q does not carry rebound=0/0", endLine)
	}
}

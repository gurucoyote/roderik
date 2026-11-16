package daemon

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/headlesslab/wand"
	"roderik/internal/agent/protocol"
	"roderik/internal/agent/snapshot"
)

func TestHandleSnapshotDesktopRetriesEmptyResult(t *testing.T) {
	prevEnsurePage := daemonEnsurePage
	prevRunSnapshot := daemonRunSnapshot
	prevSnapshotPage := daemonSnapshotPage
	t.Cleanup(func() {
		daemonEnsurePage = prevEnsurePage
		daemonRunSnapshot = prevRunSnapshot
		daemonSnapshotPage = prevSnapshotPage
	})

	pages := []*wand.Page{{}, {}}
	ensureCalls := 0
	daemonEnsurePage = func(ctx context.Context, session *Session, cfg Config) (*wand.Page, error) {
		idx := ensureCalls
		if idx >= len(pages) {
			idx = len(pages) - 1
		}
		ensureCalls++
		return pages[idx], nil
	}

	daemonSnapshotPage = func(page *wand.Page) *wand.Page { return page }

	snapshotCalls := 0
	daemonRunSnapshot = func(page *wand.Page, opts snapshot.Options) (snapshot.Result, error) {
		snapshotCalls++
		if !opts.SkipAXEnable {
			t.Fatalf("expected desktop snapshot to skip accessibility enable")
		}
		if snapshotCalls == 1 {
			return snapshot.Result{}, nil
		}
		return snapshot.Result{
			Text: "@e1 heading \"ok\"",
			Refs: snapshot.RefMap{"@e1": {Name: "ok", Role: "heading"}},
		}, nil
	}

	session := NewSession()
	req := protocol.Request{Version: protocol.Version, ID: "r1", Action: "snapshot"}
	resp := handleSnapshot(context.Background(), req, session, Config{Desktop: true})
	if resp.Success == nil || !*resp.Success {
		t.Fatalf("expected success, got %#v", resp)
	}
	if ensureCalls < 2 {
		t.Fatalf("expected rebind ensurePage call, got %d", ensureCalls)
	}
	if snapshotCalls != 2 {
		t.Fatalf("expected 2 snapshot attempts, got %d", snapshotCalls)
	}
	payload := decodeSnapshotPayload(t, resp.Data)
	if got, _ := payload["text"].(string); got == "" {
		t.Fatalf("expected non-empty snapshot text, got %#v", payload)
	}
}

func TestHandleSnapshotDesktopFailsAfterEmptyRetry(t *testing.T) {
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
	daemonRunSnapshot = func(page *wand.Page, opts snapshot.Options) (snapshot.Result, error) {
		return snapshot.Result{}, nil
	}

	session := NewSession()
	req := protocol.Request{Version: protocol.Version, ID: "r2", Action: "snapshot"}
	resp := handleSnapshot(context.Background(), req, session, Config{Desktop: true})
	if resp.Success == nil || *resp.Success {
		t.Fatalf("expected error, got %#v", resp)
	}
	if resp.Error != "snapshot: empty accessibility snapshot" {
		t.Fatalf("unexpected error %q", resp.Error)
	}
}

func decodeSnapshotPayload(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	return payload
}

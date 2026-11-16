package daemon

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/headlesslab/wand"
)

func TestInstallMutationCounterJSIsValid(t *testing.T) {
	js := installMutationCounterJS
	if !strings.Contains(js, "MutationObserver") {
		t.Error("expected JS to contain MutationObserver")
	}
	if !strings.Contains(js, "__piMutationCounter") {
		t.Error("expected JS to contain __piMutationCounter")
	}
}

func TestReadSettleStateJSWithFocus(t *testing.T) {
	js := readSettleStateJS(true)
	if !strings.Contains(js, "activeElement") {
		t.Error("expected JS to check activeElement when checkFocus=true")
	}
}

func TestReadSettleStateJSWithoutFocus(t *testing.T) {
	js := readSettleStateJS(false)
	if strings.Contains(js, "activeElement") {
		t.Error("expected JS to NOT check activeElement when checkFocus=false")
	}
}

func TestDefaultSettleOptions(t *testing.T) {
	opts := DefaultSettleOptions()
	if opts.TimeoutMs != defaultTimeoutMs {
		t.Errorf("expected TimeoutMs=%d, got %d", defaultTimeoutMs, opts.TimeoutMs)
	}
	if opts.CheckFocusStability != true {
		t.Error("expected CheckFocusStability=true")
	}
}

func TestFormatSettleResponse(t *testing.T) {
	settle := SettleResult{Mode: "adaptive", Ms: 420, Reason: "dom_quiet", Polls: 8}
	state := CompactPageState{URL: "https://example.com", Title: "Example", Focus: "input#search"}
	resp := FormatSettleResponse(settle, state)

	settleMap, ok := resp["settle"].(map[string]any)
	if !ok {
		t.Fatal("expected settle to be a map")
	}
	if settleMap["reason"] != "dom_quiet" {
		t.Errorf("expected reason=dom_quiet, got %v", settleMap["reason"])
	}

	stateMap, ok := resp["state"].(map[string]any)
	if !ok {
		t.Fatal("expected state to be a map")
	}
	if stateMap["url"] != "https://example.com" {
		t.Errorf("expected url=https://example.com, got %v", stateMap["url"])
	}
}

func TestSettleAfterActionNilPage(t *testing.T) {
	ctx := context.Background()
	result := SettleAfterAction(ctx, nil, DefaultSettleOptions())
	if result.Reason != "skipped_nil_page" {
		t.Errorf("expected reason=skipped_nil_page, got %q", result.Reason)
	}
	if result.Polls != 0 {
		t.Errorf("expected polls=0, got %d", result.Polls)
	}
}

func TestSettleAfterActionObserverInstallFailed(t *testing.T) {
	prev := daemonEnsureMutationCounter
	t.Cleanup(func() { daemonEnsureMutationCounter = prev })

	daemonEnsureMutationCounter = func(ctx context.Context, page *wand.Page) error {
		return errors.New("mock install failure")
	}

	ctx := context.Background()
	result := SettleAfterAction(ctx, &wand.Page{}, DefaultSettleOptions())
	if result.Reason != "observer_install_failed" {
		t.Errorf("expected reason=observer_install_failed, got %q", result.Reason)
	}
	if result.Polls != 0 {
		t.Errorf("expected polls=0, got %d", result.Polls)
	}
}

func TestSettleAfterActionContextCanceled(t *testing.T) {
	prevEnsure := daemonEnsureMutationCounter
	t.Cleanup(func() { daemonEnsureMutationCounter = prevEnsure })

	prevRead := daemonReadSettleState
	t.Cleanup(func() { daemonReadSettleState = prevRead })

	daemonEnsureMutationCounter = func(ctx context.Context, page *wand.Page) error {
		return nil
	}
	daemonReadSettleState = func(page *wand.Page, checkFocus bool) settleState {
		return settleState{MutationCount: 0, FocusDescriptor: ""}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result := SettleAfterAction(ctx, &wand.Page{}, DefaultSettleOptions())
	if result.Reason != "context_canceled" {
		t.Errorf("expected reason=context_canceled, got %q", result.Reason)
	}
}

func TestSettleAfterActionZeroMutationShortcut(t *testing.T) {
	prevEnsure := daemonEnsureMutationCounter
	t.Cleanup(func() { daemonEnsureMutationCounter = prevEnsure })

	prevRead := daemonReadSettleState
	t.Cleanup(func() { daemonReadSettleState = prevRead })

	daemonEnsureMutationCounter = func(ctx context.Context, page *wand.Page) error {
		return nil
	}
	daemonReadSettleState = func(page *wand.Page, checkFocus bool) settleState {
		return settleState{MutationCount: 0, FocusDescriptor: ""}
	}

	ctx := context.Background()
	result := SettleAfterAction(ctx, &wand.Page{}, SettleOptions{
		TimeoutMs:           500,
		PollMs:              50,
		QuietWindowMs:       80,
		CheckFocusStability: true,
	})
	if result.Reason != "zero_mutation_shortcut" {
		t.Errorf("expected reason=zero_mutation_shortcut, got %q", result.Reason)
	}
}

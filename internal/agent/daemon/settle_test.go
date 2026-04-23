package daemon

import (
	"strings"
	"testing"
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

package daemon

import (
	"context"
	"fmt"
	"time"

	"roderik/internal/browserdriver"
)

// SettleOptions controls adaptive DOM settling behavior.
type SettleOptions struct {
	TimeoutMs           int  `json:"timeout_ms,omitempty"`
	PollMs              int  `json:"poll_ms,omitempty"`
	QuietWindowMs       int  `json:"quiet_window_ms,omitempty"`
	CheckFocusStability bool `json:"check_focus_stability,omitempty"`
}

// SettleResult describes the outcome of a settle operation.
type SettleResult struct {
	Mode   string `json:"settle_mode"`
	Ms     int    `json:"settle_ms"`
	Reason string `json:"settle_reason"`
	Polls  int    `json:"settle_polls"`
}

// CompactPageState is a small snapshot of page state after an action.
type CompactPageState struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	Focus string `json:"focus,omitempty"`
}

const (
	zeroMutationThresholdMs = 60
	zeroMutationQuietMs     = 30
	defaultTimeoutMs        = 1500
	defaultPollMs           = 50
	defaultQuietWindowMs    = 80
)

// installMutationCounterJS installs a MutationObserver on window.__piMutationCounter.
var installMutationCounterJS = `(() => {` +
	`const key = "__piMutationCounter";` +
	`const installedKey = "__piMutationCounterInstalled";` +
	`const w = window;` +
	`if (typeof w[key] !== "number") w[key] = 0;` +
	`if (w[installedKey]) return;` +
	`const observer = new MutationObserver(() => {` +
	`const current = typeof w[key] === "number" ? w[key] : 0;` +
	`w[key] = current + 1;` +
	`});` +
	`observer.observe(document.documentElement || document.body, {` +
	`subtree: true, childList: true, attributes: true, characterData: true` +
	`});` +
	`w[installedKey] = true;` +
	`})()`

// readSettleStateJS returns JS that reads the mutation counter and optionally focus state.
func readSettleStateJS(checkFocus bool) string {
	if checkFocus {
		return `(() => {` +
			`const w = window;` +
			`const mc = typeof w.__piMutationCounter === "number" ? w.__piMutationCounter : 0;` +
			`const el = document.activeElement;` +
			`if (!el || el === document.body || el === document.documentElement) {` +
			`return { mutationCount: mc, focusDescriptor: "" };` +
			`}` +
			`const id = el.id ? "#" + el.id : "";` +
			`const role = el.getAttribute("role") || "";` +
			`const name = (el.getAttribute("aria-label") || el.getAttribute("name") || "").trim();` +
			`return { mutationCount: mc, focusDescriptor: el.tagName.toLowerCase() + id + "|" + role + "|" + name };` +
			`})()`
	}
	return `(() => {` +
		`const w = window;` +
		`const mc = typeof w.__piMutationCounter === "number" ? w.__piMutationCounter : 0;` +
		`return { mutationCount: mc, focusDescriptor: "" };` +
		`})()`
}

// ensureMutationCounter installs the MutationObserver if not already present.
// Returns an error if page is nil or the JS injection fails.
func ensureMutationCounter(ctx context.Context, page *browserdriver.Page) error {
	if page == nil {
		return fmt.Errorf("settle: page is nil")
	}
	_, err := page.Timeout(10 * time.Second).Eval(installMutationCounterJS)
	if err != nil {
		return fmt.Errorf("settle: failed to install mutation observer: %w", err)
	}
	return nil
}

type settleState struct {
	MutationCount   float64 `json:"mutationCount"`
	FocusDescriptor string  `json:"focusDescriptor"`
}

// SettleAfterAction performs adaptive DOM settling after a browser action.
func SettleAfterAction(ctx context.Context, page *browserdriver.Page, opts SettleOptions) SettleResult {
	if page == nil {
		return SettleResult{Mode: "adaptive", Ms: 0, Reason: "skipped_nil_page", Polls: 0}
	}

	timeoutMs := opts.TimeoutMs
	if timeoutMs < 150 {
		timeoutMs = defaultTimeoutMs
	}
	pollMs := opts.PollMs
	if pollMs < 20 {
		pollMs = defaultPollMs
	}
	if pollMs > 100 {
		pollMs = 100
	}
	quietWindowMs := opts.QuietWindowMs
	if quietWindowMs < 60 {
		quietWindowMs = defaultQuietWindowMs
	}
	checkFocus := opts.CheckFocusStability

	if err := daemonEnsureMutationCounter(ctx, page); err != nil {
		return SettleResult{Mode: "adaptive", Ms: 0, Reason: "observer_install_failed", Polls: 0}
	}

	start := time.Now()
	var polls int
	var lastActivity time.Time
	var totalMutationsSeen float64
	var previousMutationCount float64
	var previousFocus string
	activeQuietWindowMs := quietWindowMs

	// Read initial state
	state := daemonReadSettleState(page, checkFocus)
	previousMutationCount = state.MutationCount
	previousFocus = state.FocusDescriptor
	lastActivity = start

	deadline := start.Add(time.Duration(timeoutMs) * time.Millisecond)
	for time.Now().Before(deadline) {
		// Respect context cancellation instead of sleeping blindly
		select {
		case <-ctx.Done():
			return SettleResult{
				Mode:   "adaptive",
				Ms:     int(time.Since(start).Milliseconds()),
				Reason: "context_canceled",
				Polls:  polls,
			}
		case <-time.After(time.Duration(pollMs) * time.Millisecond):
		}

		polls++
		now := time.Now()

		state := daemonReadSettleState(page, checkFocus)

		if state.MutationCount > previousMutationCount {
			totalMutationsSeen += state.MutationCount - previousMutationCount
			previousMutationCount = state.MutationCount
			lastActivity = now
		}

		if checkFocus && state.FocusDescriptor != previousFocus {
			previousFocus = state.FocusDescriptor
			lastActivity = now
		}

		elapsedMs := time.Since(start).Milliseconds()
		if totalMutationsSeen == 0 && elapsedMs >= zeroMutationThresholdMs && activeQuietWindowMs != zeroMutationQuietMs {
			activeQuietWindowMs = zeroMutationQuietMs
		}

		quietElapsed := now.Sub(lastActivity).Milliseconds()
		if quietElapsed >= int64(activeQuietWindowMs) {
			usedShortcut := activeQuietWindowMs == zeroMutationQuietMs && totalMutationsSeen == 0
			reason := "dom_quiet"
			if usedShortcut {
				reason = "zero_mutation_shortcut"
			}
			return SettleResult{
				Mode:   "adaptive",
				Ms:     int(time.Since(start).Milliseconds()),
				Reason: reason,
				Polls:  polls,
			}
		}
	}

	return SettleResult{
		Mode:   "adaptive",
		Ms:     int(time.Since(start).Milliseconds()),
		Reason: "timeout_fallback",
		Polls:  polls,
	}
}

// CaptureCompactPageState returns a small state snapshot of the current page.
func CaptureCompactPageState(page *browserdriver.Page) CompactPageState {
	state := CompactPageState{}
	info, err := page.Info()
	if err == nil && info != nil {
		state.URL = info.URL
		state.Title = info.Title
	}
	// Try to get focused element
	res, err := page.Timeout(5 * time.Second).Eval(`(() => {
		const el = document.activeElement;
		if (!el || el === document.body || el === document.documentElement) return "";
		const id = el.id ? "#" + el.id : "";
		return el.tagName.toLowerCase() + id;
	})()`)
	if err == nil && res != nil {
		if s, ok := res.Value.Val().(string); ok {
			state.Focus = s
		}
	}
	return state
}

func readSettleState(page *browserdriver.Page, checkFocus bool) settleState {
	js := readSettleStateJS(checkFocus)
	res, err := page.Timeout(8 * time.Second).Eval(js)
	if err != nil {
		return settleState{}
	}
	var state settleState
	val := res.Value.Val()
	if m, ok := val.(map[string]any); ok {
		if mc, ok := m["mutationCount"].(float64); ok {
			state.MutationCount = mc
		}
		if fd, ok := m["focusDescriptor"].(string); ok {
			state.FocusDescriptor = fd
		}
	}
	return state
}

// DefaultSettleOptions returns sensible defaults for post-action settling.
func DefaultSettleOptions() SettleOptions {
	return SettleOptions{
		TimeoutMs:           defaultTimeoutMs,
		PollMs:              defaultPollMs,
		QuietWindowMs:       defaultQuietWindowMs,
		CheckFocusStability: true,
	}
}

// SettleAndCapture performs settle and returns both settle result and compact state.
func SettleAndCapture(ctx context.Context, page *browserdriver.Page, opts SettleOptions) (SettleResult, CompactPageState) {
	settle := SettleAfterAction(ctx, page, opts)
	state := CaptureCompactPageState(page)
	return settle, state
}

// FormatSettleResponse builds a map suitable for inclusion in a daemon response.
func FormatSettleResponse(settle SettleResult, state CompactPageState) map[string]any {
	return map[string]any{
		"settle": map[string]any{
			"mode":   settle.Mode,
			"ms":     settle.Ms,
			"reason": settle.Reason,
			"polls":  settle.Polls,
		},
		"state": map[string]any{
			"url":   state.URL,
			"title": state.Title,
			"focus": state.Focus,
		},
	}
}
